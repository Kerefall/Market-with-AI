package order

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestCheckoutRetryDoesNotDuplicateOrders(t *testing.T) {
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
	schema := fmt.Sprintf("checkout_fixture_%d", time.Now().UnixNano())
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
	_, err = pool.Exec(ctx, `INSERT INTO users(email,password_hash,role_id) VALUES('checkout@example.test','fixture',1);
 INSERT INTO shops(owner_id,name,status) VALUES(1,'Fixture','approved');
 INSERT INTO products(shop_id,name,price,stock,status) VALUES(1,'Fixture product',123.45,100,'published');`)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(pool)
	in := createInput{RequestID: "81b1c652-652b-4bfc-b278-6629b8554005", CustomerName: "Fixture", CustomerPhone: "79000000000", CustomerEmail: "buyer@example.test", DeliveryAddress: "Fixture", DeliveryMethod: "pickup"}
	in.Items = append(in.Items, struct {
		ProductID int64  `json:"product_id"`
		VariantID string `json:"variant_id"`
		Quantity  int    `json:"quantity"`
	}{ProductID: 1, Quantity: 2})
	if msg := in.validate(); msg != "" {
		t.Fatal(msg)
	}
	var wg sync.WaitGroup
	results := make(chan []*Order, 3)
	failures := make(chan error, 3)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			orders, err := h.create(ctx, in)
			if err != nil {
				failures <- err
			} else {
				results <- orders
			}
		}()
	}
	wg.Wait()
	close(results)
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	number := ""
	for orders := range results {
		if len(orders) != 1 {
			t.Fatal("unexpected order count")
		}
		if number != "" && number != orders[0].Number {
			t.Fatal("retry created another order")
		}
		number = orders[0].Number
	}
	var count, stock, moves int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM orders").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT stock FROM products WHERE id=1").Scan(&stock); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM stock_movements").Scan(&moves); err != nil {
		t.Fatal(err)
	}
	if count != 1 || stock != 98 || moves != 1 {
		t.Fatalf("duplicate reserve: orders=%d stock=%d moves=%d", count, stock, moves)
	}
	in.CustomerEmail = "another@example.test"
	_, err = h.create(ctx, in)
	var conflict *apiErr
	if !errors.As(err, &conflict) || conflict.Status != 409 {
		t.Fatalf("changed request not rejected: %v", err)
	}
	in.RequestID = "31c59716-1df4-4d94-8a5f-31c597160000"
	if _, err = h.create(ctx, in); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM orders").Scan(&count); err != nil || count != 2 {
		t.Fatal("new checkout not allowed")
	}
}
