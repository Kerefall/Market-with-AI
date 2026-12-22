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

func TestExpireUnpaid(t *testing.T) {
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
	schema := fmt.Sprintf("expire_fixture_%d", time.Now().UnixNano())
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
	if _, err = pool.Exec(ctx, `INSERT INTO users(email,password_hash,role_id) VALUES('expire@example.test','fixture',1);
 INSERT INTO shops(owner_id,name,status) VALUES(1,'Fixture','approved');
 INSERT INTO products(shop_id,name,price,stock,status) VALUES(1,'Fixture product',100,100,'published');`); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(pool)
	// Заказ на 2 шт.; age — сколько назад он создан, status/pay — его состояние.
	place := func(reqID string, age time.Duration, status, pay string) string {
		in := createInput{RequestID: reqID, CustomerName: "Fixture", CustomerPhone: "79000000000", CustomerEmail: "buyer@example.test", DeliveryAddress: "Fixture", DeliveryMethod: "pickup"}
		in.Items = append(in.Items, struct {
			ProductID int64  `json:"product_id"`
			VariantID string `json:"variant_id"`
			Quantity  int    `json:"quantity"`
		}{ProductID: 1, Quantity: 2})
		orders, err := h.create(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		num := orders[0].Number
		if _, err := pool.Exec(ctx, "UPDATE orders SET created_at=now()-make_interval(secs=>$2), status=$3, payment_status=$4 WHERE number=$1",
			num, age.Seconds(), status, pay); err != nil {
			t.Fatal(err)
		}
		return num
	}
	expired := place("11111111-1111-4111-8111-111111111111", 2*time.Hour, "new", "unpaid")
	failed := place("22222222-2222-4222-8222-222222222222", 2*time.Hour, "new", "failed")
	paid := place("33333333-3333-4333-8333-333333333333", 2*time.Hour, "new", "paid")
	fresh := place("44444444-4444-4444-8444-444444444444", 10*time.Minute, "new", "unpaid")
	assembling := place("55555555-5555-4555-8555-555555555555", 2*time.Hour, "assembling", "unpaid")
	// Как в демо-данных: заказ вставлен напрямую, резерва на складе нет.
	const seeded = "ORD-SEEDED-0001"
	if _, err := pool.Exec(ctx, `INSERT INTO orders(shop_id,number,customer_name,customer_phone,customer_email,delivery_address,total_amount,status,payment_status,created_at)
 VALUES(1,$1,'Seed','79000000000','seed@example.test','Seed',200,'new','unpaid',now()-interval '1 day')`, seeded); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO order_items(order_id,product_id,product_name,quantity,unit_price)
 SELECT id,1,'Fixture product',2,100 FROM orders WHERE number=$1`, seeded); err != nil {
		t.Fatal(err)
	}

	stock := func() int {
		var s int
		if err := pool.QueryRow(ctx, "SELECT stock FROM products WHERE id=1").Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := stock(); s != 90 {
		t.Fatalf("после 5 заказов по 2 шт. остаток должен быть 90, а не %d", s)
	}

	n, err := ExpireUnpaid(ctx, pool, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("должно отмениться 2 заказа, отменено %d", n)
	}
	want := map[string]string{expired: "cancelled", failed: "cancelled", paid: "new", fresh: "new", assembling: "assembling", seeded: "new"}
	for num, st := range want {
		var got string
		if err := pool.QueryRow(ctx, "SELECT status FROM orders WHERE number=$1", num).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != st {
			t.Errorf("заказ %s: статус %q, ожидали %q", num, got, st)
		}
	}
	if s := stock(); s != 94 {
		t.Fatalf("товар двух отменённых заказов должен вернуться на склад: остаток %d, ожидали 94", s)
	}
	var history, returns int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM order_status_history WHERE status='cancelled' AND changed_by IS NULL").Scan(&history); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM stock_movements WHERE kind='return'").Scan(&returns); err != nil {
		t.Fatal(err)
	}
	if history != 2 || returns != 2 {
		t.Fatalf("история: %d, движения склада: %d, ожидали по 2", history, returns)
	}
	// 6 заказов → 12 писем об оформлении; 2 автоотмены → ещё по письму покупателю и продавцу.
	var expiredMails int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM email_outbox WHERE subject LIKE '%не оплачен' OR (subject LIKE 'Заказ % отменён' AND to_email='buyer@example.test')").Scan(&expiredMails); err != nil {
		t.Fatal(err)
	}
	if expiredMails != 4 {
		t.Fatalf("писем об автоотмене %d, ожидали 4 (покупателю и продавцу по двум заказам)", expiredMails)
	}

	if n, err := ExpireUnpaid(ctx, pool, time.Hour); err != nil || n != 0 {
		t.Fatalf("повторный запуск не должен ничего отменять: n=%d err=%v", n, err)
	}
}
