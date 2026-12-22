package order

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLowStockEmail(t *testing.T) {
	dbURL := os.Getenv("PAYMENT_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("PAYMENT_TEST_DATABASE_URL не задан")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("lowstock_fixture_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for _, name := range []string{"0001_init.up.sql", "0003_cloudpayments.sql", "0004_frontend.up.sql", "0005_delivery_method.up.sql", "0006_connected_ui.up.sql", "0007_shop_events.up.sql", "0008_checkout_requests.up.sql", "0011_email_outbox.up.sql", "0012_password_reset.up.sql", "0013_uploads.up.sql", "0014_store_merchandising.up.sql", "0018_moderation_and_limits.up.sql", "0020_costs_inbox.up.sql"} {
		sql, err := os.ReadFile(filepath.Join("..", "..", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("migration %s: %v", name, err)
		}
	}
	if _, err = pool.Exec(ctx, `INSERT INTO users(email,password_hash,role_id) VALUES('seller@example.test','fixture',1);
 INSERT INTO shops(owner_id,name,status) VALUES(1,'Fixture','approved');
 INSERT INTO products(shop_id,name,price,stock,status) VALUES(1,'Лопата',100,7,'published'),(1,'Грабли',100,100,'published');`); err != nil {
		t.Fatal(err)
	}

	SetLowStockThreshold(5)
	h := NewHandler(pool)
	buy := func(reqID string, qty map[int64]int) {
		t.Helper()
		in := createInput{RequestID: reqID, CustomerName: "Fixture", CustomerPhone: "79000000000", CustomerEmail: "buyer@example.test", DeliveryAddress: "Fixture", DeliveryMethod: "pickup"}
		for id, q := range qty {
			in.Items = append(in.Items, struct {
				ProductID int64  `json:"product_id"`
				VariantID string `json:"variant_id"`
				Quantity  int    `json:"quantity"`
			}{ProductID: id, Quantity: q})
		}
		if _, err := h.create(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	lowMails := func() (n int, subject string) {
		t.Helper()
		if err := pool.QueryRow(ctx, "SELECT count(*), COALESCE(max(subject),'') FROM email_outbox WHERE subject LIKE 'Заканчива%' AND to_email='seller@example.test'").Scan(&n, &subject); err != nil {
			t.Fatal(err)
		}
		return
	}

	// 7 → 5: порог (меньше 5) не пересечён.
	buy("11111111-1111-4111-8111-111111111111", map[int64]int{1: 2, 2: 1})
	if n, _ := lowMails(); n != 0 {
		t.Fatalf("остаток 5 ещё не повод для письма, писем: %d", n)
	}
	// 5 → 4: пересёк порог — одно письмо только про лопату.
	buy("22222222-2222-4222-8222-222222222222", map[int64]int{1: 1, 2: 1})
	if n, s := lowMails(); n != 1 || s != "Заканчивается товар: Лопата" {
		t.Fatalf("писем %d, тема %q", n, s)
	}
	// 4 → 3: уже ниже порога, повторно не пишем.
	buy("33333333-3333-4333-8333-333333333333", map[int64]int{1: 1})
	if n, _ := lowMails(); n != 1 {
		t.Fatalf("повторное письмо после каждого заказа не нужно, писем: %d", n)
	}

	SetLowStockThreshold(0)
	defer SetLowStockThreshold(5)
	buy("44444444-4444-4444-8444-444444444444", map[int64]int{2: 96})
	if n, _ := lowMails(); n != 1 {
		t.Fatalf("при пороге 0 письма не отправляются, писем: %d", n)
	}
}
