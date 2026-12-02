package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestProviderConfirmation(t *testing.T) {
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
	// Отдельная временная схема не затрагивает заказы магазина.
	schema := fmt.Sprintf("payment_fixture_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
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
	_, err = pool.Exec(ctx, `CREATE TABLE orders(id BIGSERIAL PRIMARY KEY,number TEXT UNIQUE,customer_email TEXT,customer_name TEXT,total_amount NUMERIC(12,2),status TEXT DEFAULT 'new',payment_status TEXT DEFAULT 'unpaid');
 CREATE TABLE payments(id BIGSERIAL PRIMARY KEY,order_id BIGINT REFERENCES orders(id),amount NUMERIC(12,2),status TEXT,provider TEXT,provider_tx_id TEXT UNIQUE);
 INSERT INTO orders(number,customer_email,customer_name,total_amount) VALUES ('ORD-fixture','fixture@example.test','Тест',123.45),('ORD-other','other@example.test','Тест',123.45);`)
	if err != nil {
		t.Fatal(err)
	}
	model := transaction{ID: 123, PublicID: "fixture-terminal", InvoiceID: "ORD-fixture", Amount: 123.45, Currency: "RUB", Status: "Completed"}
	found := false
	var response atomic.Value
	setProviderResult := func() {
		raw, err := json.Marshal(map[string]any{"Success": found, "Model": model})
		if err != nil {
			t.Fatal(err)
		}
		response.Store(raw)
	}
	setProviderResult()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(response.Load().([]byte))
	}))
	defer server.Close()
	h := NewHandler(pool, "fixture-terminal", "fixture-secret")
	h.apiURL = server.URL
	router := chi.NewRouter()
	router.Get("/orders/{number}/payment-intent", h.Intent)
	router.Post("/orders/{number}/payment/verify", h.Verify)
	router.Post("/webhook/pay", h.Pay)
	router.Post("/webhook/fail", h.Fail)
	request := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w
	}
	verify := func(email, id string) *httptest.ResponseRecorder {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"email": email, "transaction_id": id})
		return request("POST", "/orders/ORD-fixture/payment/verify", string(body))
	}
	assertStatus := func(w *httptest.ResponseRecorder, code int) {
		t.Helper()
		if w.Code != code {
			t.Fatalf("status %d, want %d: %s", w.Code, code, w.Body.String())
		}
	}
	status := func() string {
		t.Helper()
		var got string
		if err := pool.QueryRow(ctx, "SELECT payment_status FROM orders WHERE number='ORD-fixture'").Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	webhook := func(kind, number, amount, id string) *httptest.ResponseRecorder {
		t.Helper()
		body := url.Values{"InvoiceId": {number}, "Amount": {amount}, "Currency": {"RUB"}, "TransactionId": {id}, "Status": {"Completed"}}.Encode()
		mac := hmac.New(sha256.New, []byte("fixture-secret"))
		mac.Write([]byte(body))
		req := httptest.NewRequest("POST", "/webhook/"+kind, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Content-HMAC", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	assertStatus(verify("wrong@example.test", "123"), 404)
	assertStatus(verify("fixture@example.test", "not-a-number"), 400)
	assertStatus(verify("fixture@example.test", "123"), 200)
	if status() != "unpaid" {
		t.Fatal("nonexistent payment changed order")
	}
	intent := request("GET", "/orders/ORD-fixture/payment-intent?email=fixture%40example.test", "")
	assertStatus(intent, 200)
	if strings.Contains(intent.Body.String(), "fixture-secret") || !strings.Contains(intent.Body.String(), `"amount":123.45`) {
		t.Fatal("incorrect widget parameters")
	}
	found = true
	model.InvoiceID = "ORD-other"
	setProviderResult()
	assertStatus(verify("fixture@example.test", "123"), 409)
	model.InvoiceID = "ORD-fixture"
	model.Amount = 1
	setProviderResult()
	assertStatus(verify("fixture@example.test", "123"), 409)
	if status() != "unpaid" {
		t.Fatal("unrelated payment changed order")
	}
	model.Amount = 123.45
	model.Status = "Authorized"
	setProviderResult()
	assertStatus(verify("fixture@example.test", "123"), 200)
	if status() != "unpaid" {
		t.Fatal("authorization alone marked order paid")
	}
	model.Status = "Declined"
	setProviderResult()
	assertStatus(verify("fixture@example.test", "123"), 200)
	if status() != "failed" {
		t.Fatal("decline not recorded")
	}
	model.Status = "Completed"
	setProviderResult()
	assertStatus(verify("fixture@example.test", "123"), 200)
	if status() != "paid" {
		t.Fatal("verified payment not recorded")
	}
	for i := 0; i < 2; i++ {
		w := webhook("pay", "ORD-fixture", "123.45", "123")
		assertStatus(w, 200)
		if !strings.Contains(w.Body.String(), `"code":0`) {
			t.Fatal("repeat notification rejected")
		}
	}
	assertStatus(webhook("fail", "ORD-fixture", "123.45", "123"), 200)
	if status() != "paid" {
		t.Fatal("late failure downgraded successful payment")
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM payments WHERE order_id=1").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("duplicate payments: %d", count)
	}
	assertStatus(webhook("pay", "ORD-other", "123.45", "123"), 500)
	var other string
	if err := pool.QueryRow(ctx, "SELECT payment_status FROM orders WHERE number='ORD-other'").Scan(&other); err != nil {
		t.Fatal(err)
	}
	if other != "unpaid" {
		t.Fatal("one transaction paid two orders")
	}
	assertStatus(request("GET", "/orders/ORD-fixture/payment-intent?email=fixture%40example.test", ""), 409)
}
