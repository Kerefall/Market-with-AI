package payment

import (
	"context"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDemoRequiresExplicitMode(t *testing.T) {
	for _, tc := range []struct {
		public, secret string
		enable, want   bool
	}{
		{"", "", false, false}, {"", "", true, true}, {"own-terminal", "own-secret", true, false},
	} {
		h := NewHandler(nil, tc.public, tc.secret)
		h.EnablePublicDemo(tc.enable)
		if h.PublicDemoEnabled() != tc.want {
			t.Fatal("incorrect public demo mode")
		}
		if !tc.want {
			w := httptest.NewRecorder()
			h.DemoComplete(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"transaction_id":"123"}`)))
			if w.Code != 404 {
				t.Fatal("demo payment accessible outside demo mode")
			}
		}
	}
}

func TestDemoPaymentLifecycle(t *testing.T) {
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
	schema := fmt.Sprintf("demo_payment_fixture_%d", time.Now().UnixNano())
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
	_, err = pool.Exec(ctx, `CREATE TABLE orders(id BIGSERIAL PRIMARY KEY,number TEXT UNIQUE,customer_email TEXT,total_amount NUMERIC(12,2),status TEXT DEFAULT 'new',payment_status TEXT DEFAULT 'unpaid');
 CREATE TABLE payments(id BIGSERIAL PRIMARY KEY,order_id BIGINT REFERENCES orders(id),amount NUMERIC(12,2),status TEXT,provider TEXT,provider_tx_id TEXT UNIQUE);
 INSERT INTO orders(number,customer_email,total_amount,status) VALUES ('ORD-demo','fixture@example.test',123.45,'new'),('ORD-other','other@example.test',123.45,'new'),('ORD-cancel','fixture@example.test',123.45,'cancelled'),('ORD-free','fixture@example.test',0,'new');`)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(pool, "", "")
	h.EnablePublicDemo(true)
	router := chi.NewRouter()
	router.Get("/orders/{number}/payment-intent", h.Intent)
	router.Post("/orders/{number}/payment/demo-complete", h.DemoComplete)
	req := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w
	}
	assertCode := func(w *httptest.ResponseRecorder, want int) {
		t.Helper()
		if w.Code != want {
			t.Fatalf("status %d, want %d: %s", w.Code, want, w.Body.String())
		}
	}
	intent := req("GET", "/orders/ORD-demo/payment-intent?email=fixture%40example.test", "")
	assertCode(intent, 200)
	if strings.Contains(intent.Body.String(), "fixture@example.test") || strings.Contains(intent.Body.String(), "autoClose") || strings.Contains(intent.Body.String(), "ORD-demo") || !strings.Contains(intent.Body.String(), `"amount":123.45`) {
		t.Fatal("invalid public demo intent")
	}
	assertCode(req("GET", "/orders/ORD-cancel/payment-intent?email=fixture%40example.test", ""), 409)
	assertCode(req("GET", "/orders/ORD-free/payment-intent?email=fixture%40example.test", ""), 409)
	body := `{"email":"fixture@example.test","transaction_id":"123"}`
	assertCode(req("POST", "/orders/ORD-demo/payment/demo-complete", `{"email":"wrong@example.test","transaction_id":"123"}`), 404)
	assertCode(req("POST", "/orders/ORD-demo/payment/demo-complete", `{"email":"fixture@example.test","transaction_id":"bad"}`), 400)
	assertCode(req("POST", "/orders/ORD-cancel/payment/demo-complete", body), 409)
	assertCode(req("POST", "/orders/ORD-free/payment/demo-complete", body), 409)
	for i := 0; i < 2; i++ {
		assertCode(req("POST", "/orders/ORD-demo/payment/demo-complete", body), 200)
	}
	assertCode(req("GET", "/orders/ORD-demo/payment-intent?email=fixture%40example.test", ""), 409)
	assertCode(req("POST", "/orders/ORD-other/payment/demo-complete", `{"email":"other@example.test","transaction_id":"123"}`), 409)
	var paid, provider string
	var count int
	err = pool.QueryRow(ctx, "SELECT payment_status FROM orders WHERE number='ORD-demo'").Scan(&paid)
	if err != nil || paid != "paid" {
		t.Fatalf("payment not persisted: %s %v", paid, err)
	}
	err = pool.QueryRow(ctx, "SELECT count(*),min(provider) FROM payments").Scan(&count, &provider)
	if err != nil || count != 1 || provider != "cloudpayments_demo" {
		t.Fatalf("invalid demo payment record: %d %s %v", count, provider, err)
	}
	err = pool.QueryRow(ctx, "SELECT payment_status FROM orders WHERE number='ORD-other'").Scan(&paid)
	if err != nil || paid != "unpaid" {
		t.Fatal("one transaction paid another order")
	}
}
