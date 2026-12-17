package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"shopai/internal/config"
	"shopai/internal/payment"
	"shopai/migrations"
)

func TestOrderMoneyFlow(t *testing.T) {
	url := os.Getenv("PAYMENT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("PAYMENT_TEST_DATABASE_URL не задан")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("money_fixture_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	pc, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	pc.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	entries, _ := migrations.FS.ReadDir(".")
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sql") || strings.HasSuffix(e.Name(), ".down.sql") || e.Name() == "0002_demo.sql" {
			continue
		}
		raw, _ := migrations.FS.ReadFile(e.Name())
		if _, err = pool.Exec(ctx, string(raw)); err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
	}
	router := NewRouter(pool, &config.Config{JWTSecret: "money-fixture-secret-32", CPPublicDemo: true})
	call := func(method, path, token, body string, want int) map[string]any {
		t.Helper()
		r := httptest.NewRequest(method, "/api"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	credentials := `{"email":"money-owner@example.test","password":"fixture-password","role":"seller"}`
	call("POST", "/auth/register", "", credentials, 201)
	token := call("POST", "/auth/login", "", credentials, 200)["token"].(string)
	sid := int64(call("GET", "/shop", token, "", 200)["id"].(float64))
	if _, err = pool.Exec(ctx, "UPDATE shops SET status='approved' WHERE id=$1", sid); err != nil {
		t.Fatal(err)
	}
	p := call("POST", "/seller/products", token, `{"name":"Money fixture","price":125,"stock":20}`, 201)
	pid := int64(p["id"].(float64))
	pool.Exec(ctx, "UPDATE products SET status='published' WHERE id=$1", pid)
	created := call("POST", "/orders", "", fmt.Sprintf(`{"customer_name":"Fixture","customer_phone":"79000000000","customer_email":"money-buyer@example.test","delivery_method":"pickup","delivery_address":"Fixture","items":[{"product_id":%d,"quantity":2}]}`, pid), 201)
	o := created["orders"].([]any)[0].(map[string]any)
	id := int64(o["id"].(float64))
	number := o["number"].(string)
	path := fmt.Sprintf("/seller/orders/%d/status", id)
	call("PATCH", path, token, `{"status":"assembling"}`, 409)
	a := call("GET", "/seller/analytics?days=7", token, "", 200)
	if a["revenue"] != float64(0) || a["orders_count"] != float64(0) {
		t.Fatalf("unpaid included in analytics: %v", a)
	}
	call("POST", "/orders/"+number+"/payment/demo-complete", "", `{"email":"money-buyer@example.test","transaction_id":"987654321"}`, 200)
	a = call("GET", "/seller/analytics?days=7", token, "", 200)
	if a["revenue"] != float64(250) || a["orders_count"] != float64(1) {
		t.Fatalf("paid missing from analytics: %v", a)
	}
	call("PATCH", path, token, `{"status":"assembling"}`, 200)
	cancelled := call("PATCH", path, token, `{"status":"cancelled"}`, 200)
	if cancelled["payment_status"] != "refund_pending" {
		t.Fatalf("refund not queued: %v", cancelled)
	}
	call("PATCH", path, token, `{"status":"cancelled"}`, 200)
	var stock, count int
	pool.QueryRow(ctx, "SELECT stock FROM products WHERE id=$1", pid).Scan(&stock)
	pool.QueryRow(ctx, "SELECT count(*) FROM payment_refunds WHERE order_id=$1", id).Scan(&count)
	if stock != 20 || count != 1 {
		t.Fatalf("duplicate cancellation: stock=%d refunds=%d", stock, count)
	}
	worker := payment.NewHandler(pool, "", "")
	worker.EnablePublicDemo(true)
	if ok, e := worker.ProcessRefund(ctx); e != nil || !ok {
		t.Fatalf("refund worker: %v %v", ok, e)
	}
	got := call("GET", "/orders/"+number+"?email=money-buyer@example.test", "", "", 200)
	if got["payment_status"] != "refunded" || got["status"] != "cancelled" {
		t.Fatalf("refund missing: %v", got)
	}
	call("PATCH", path, token, `{"status":"shipped"}`, 409)
	a = call("GET", "/seller/analytics?days=7", token, "", 200)
	if a["revenue"] != float64(0) {
		t.Fatal("cancelled refund included in revenue")
	}
	// Старый оплаченный и отменённый заказ можно вернуть без повторного движения по складу.
	pool.Exec(ctx, "DELETE FROM payment_refunds WHERE order_id=$1", id)
	pool.Exec(ctx, "UPDATE orders SET payment_status='paid' WHERE id=$1", id)
	legacy := call("PATCH", path, token, `{"status":"cancelled"}`, 200)
	if legacy["payment_status"] != "refund_pending" {
		t.Fatal("legacy refund not queued")
	}
	call("PATCH", path, token, `{"status":"cancelled"}`, 200)
	pool.QueryRow(ctx, "SELECT stock FROM products WHERE id=$1", pid).Scan(&stock)
	if stock != 20 {
		t.Fatal("legacy refund restored stock twice")
	}
	// Бесплатный заказ можно собирать без фиктивной оплаты.
	pool.Exec(ctx, "UPDATE products SET price=0 WHERE id=$1", pid)
	zero := call("POST", "/orders", "", fmt.Sprintf(`{"customer_name":"Fixture","customer_phone":"79000000000","customer_email":"free@example.test","delivery_address":"Fixture","items":[{"product_id":%d,"quantity":1}]}`, pid), 201)["orders"].([]any)[0].(map[string]any)
	call("PATCH", fmt.Sprintf("/seller/orders/%.0f/status", zero["id"]), token, `{"status":"assembling"}`, 200)
}
