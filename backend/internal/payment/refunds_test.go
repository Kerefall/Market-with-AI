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
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"shopai/migrations"
)

func refundFixture(t *testing.T) (*pgxpool.Pool, *Handler) {
	t.Helper()
	url := os.Getenv("PAYMENT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("PAYMENT_TEST_DATABASE_URL не задан")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("refund_fixture_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	pc, _ := pgxpool.ParseConfig(url)
	pc.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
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
	_, err = pool.Exec(ctx, `INSERT INTO users(email,password_hash,role_id) VALUES('refund-owner@example.test','fixture',1);
 INSERT INTO shops(owner_id,name,status) VALUES(1,'Refund fixture','approved');
 INSERT INTO orders(shop_id,number,customer_name,customer_phone,customer_email,delivery_address,total_amount,status,payment_status)
 VALUES(1,'ORD-refund','Fixture','79000000000','refund-buyer@example.test','Fixture',123.45,'cancelled','paid');
 INSERT INTO payments(order_id,amount,status,provider,provider_tx_id) VALUES(1,123.45,'success','cloudpayments','123');`)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(pool, "fixture-terminal", "fixture-secret")
	return pool, h
}

func TestRefundDeliveryAndLatePayment(t *testing.T) {
	pool, h := refundFixture(t)
	ctx := context.Background()
	tx, _ := pool.Begin(ctx)
	if err := QueueRefund(ctx, tx, 1); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, key, ok := r.BasicAuth()
		if !ok || user != "fixture-terminal" || key != "fixture-secret" {
			t.Error("provider authentication missing")
		}
		if r.URL.Path == "/payments/refund" {
			requests.Add(1)
			var body struct {
				TransactionID int64 `json:"TransactionId"`
				Amount        float64
			}
			json.NewDecoder(r.Body).Decode(&body)
			if body.TransactionID != 123 || body.Amount != 123.45 || r.Header.Get("X-Request-ID") != "market-full-refund-123" {
				t.Error("incorrect refund request")
			}
			fmt.Fprint(w, `{"Success":true,"Model":{"TransactionId":456}}`)
		} else {
			fmt.Fprint(w, `{"Success":true,"Model":{"TransactionId":456,"PublicId":"fixture-terminal","Amount":123.45,"Currency":"RUB","Status":"Completed","Type":1}}`)
		}
	}))
	defer server.Close()
	h.apiURL = server.URL
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := h.ProcessRefund(ctx); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if requests.Load() != 1 {
		t.Fatalf("duplicate refunds: %d", requests.Load())
	}
	pool.Exec(ctx, "UPDATE payment_refunds SET next_attempt_at=now()")
	if _, err := h.ProcessRefund(ctx); err != nil {
		t.Fatal(err)
	}
	var state string
	pool.QueryRow(ctx, "SELECT payment_status FROM orders WHERE id=1").Scan(&state)
	if state != "refunded" {
		t.Fatalf("refund status: %s", state)
	}
	// Повтор Pay и Fail не должны возвращать заказ в paid/failed или создавать новый возврат.
	o := &orderRow{id: 1, total: 123.45, status: "cancelled", payStatus: "paid"}
	if err := h.record(ctx, o, "123", 123.45, true); err != nil {
		t.Fatal(err)
	}
	if err := h.record(ctx, o, "999", 123.45, false); err != nil {
		t.Fatal(err)
	}
	pool.QueryRow(ctx, "SELECT payment_status FROM orders WHERE id=1").Scan(&state)
	if state != "refunded" {
		t.Fatalf("late callback changed refund: %s", state)
	}
	// Подписанный дубль Refund не создаёт повторное письмо.
	body := "TransactionId=456&PaymentTransactionId=123&Amount=123.45&OperationType=Refund"
	for i := 0; i < 2; i++ {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		m := hmac.New(sha256.New, []byte("fixture-secret"))
		m.Write([]byte(body))
		r.Header.Set("Content-HMAC", base64.StdEncoding.EncodeToString(m.Sum(nil)))
		w := httptest.NewRecorder()
		h.Refund(w, r)
		if w.Body.String() != "{\"code\":0}\n" {
			t.Fatalf("refund callback: %s", w.Body.String())
		}
	}
	var count int
	pool.QueryRow(ctx, "SELECT count(*) FROM email_outbox").Scan(&count)
	if count != 1 {
		t.Fatalf("duplicate refund messages: %d", count)
	}
}

func TestRefundUncertainResponseUsesSameRequest(t *testing.T) {
	pool, h := refundFixture(t)
	ctx := context.Background()
	tx, _ := pool.Begin(ctx)
	QueueRefund(ctx, tx, 1)
	tx.Commit(ctx)
	var requests int
	lookup := "invalid provider response"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/payments/refund" {
			fmt.Fprint(w, lookup)
			return
		}
		requests++
		if r.Header.Get("X-Request-ID") != "market-full-refund-123" {
			t.Error("unstable request id")
		}
		fmt.Fprint(w, "invalid provider response")
	}))
	defer server.Close()
	h.apiURL = server.URL
	for i := 0; i < 2; i++ {
		if _, err := h.ProcessRefund(ctx); err != nil {
			t.Fatal(err)
		}
		pool.Exec(ctx, "UPDATE payment_refunds SET next_attempt_at=now()")
	}
	if requests != 2 {
		t.Fatal("uncertain request not retried")
	}
	// step запускает обработку, как будто первая попытка была age назад, и возвращает статус заказа.
	step := func(age string) (state string) {
		t.Helper()
		pool.Exec(ctx, "UPDATE payment_refunds SET first_attempt_at=now()-$1::interval, next_attempt_at=now()", age)
		if _, err := h.ProcessRefund(ctx); err != nil {
			t.Fatal(err)
		}
		pool.QueryRow(ctx, "SELECT payment_status FROM orders WHERE id=1").Scan(&state)
		return state
	}
	// Провайдер помнит номер запроса час: позже вслепую повторять нельзя, ждём его ответа.
	if state := step("1 hour"); requests != 2 || state != "refund_pending" {
		t.Fatalf("повтор без проверки платежа: requests=%d state=%s", requests, state)
	}
	payment := `{"Success":true,"Model":{"TransactionId":123,"PublicId":"fixture-terminal","Amount":123.45,"Currency":"RUB","Status":"Completed","Refunded":%v}}`
	lookup = fmt.Sprintf(payment, false)
	if state := step("1 hour"); requests != 3 || state != "refund_pending" {
		t.Fatalf("платёж не возвращён, нужен повтор: requests=%d state=%s", requests, state)
	}
	if state := step("25 hours"); requests != 3 || state != "refund_failed" {
		t.Fatalf("через сутки нужен человек: requests=%d state=%s", requests, state)
	}
	pool.Exec(ctx, "UPDATE payment_refunds SET status='pending'")
	lookup = fmt.Sprintf(payment, true)
	if state := step("25 hours"); requests != 3 || state != "refunded" {
		t.Fatalf("возврат уже выполнен: requests=%d state=%s", requests, state)
	}
}

func TestLatePaymentQueuesRefund(t *testing.T) {
	pool, h := refundFixture(t)
	ctx := context.Background()
	pool.Exec(ctx, "DELETE FROM payments; UPDATE orders SET payment_status='unpaid'")
	if err := h.record(ctx, &orderRow{id: 1, total: 123.45, status: "cancelled", payStatus: "unpaid"}, "123", 123.45, true); err != nil {
		t.Fatal(err)
	}
	var status string
	pool.QueryRow(ctx, "SELECT payment_status FROM orders WHERE id=1").Scan(&status)
	if status != "refund_pending" {
		t.Fatalf("cancelled order revived: %s", status)
	}
}

func TestRejectedRefundNeedsAttention(t *testing.T) {
	pool, h := refundFixture(t)
	ctx := context.Background()
	tx, _ := pool.Begin(ctx)
	if err := QueueRefund(ctx, tx, 1); err != nil {
		t.Fatal(err)
	}
	tx.Commit(ctx)
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		fmt.Fprint(w, `{"Success":false,"Message":"Rejected"}`)
	}))
	defer server.Close()
	h.apiURL = server.URL
	if _, err := h.ProcessRefund(ctx); err != nil {
		t.Fatal(err)
	}
	var status string
	pool.QueryRow(ctx, "SELECT payment_status FROM orders WHERE id=1").Scan(&status)
	if status != "refund_failed" {
		t.Fatalf("rejected refund presented as successful: %s", status)
	}
	if processed, err := h.ProcessRefund(ctx); err != nil || processed || requests != 1 {
		t.Fatalf("rejected refund sent again: %v %v %d", processed, err, requests)
	}
}

func TestRefundNotificationRejectsUnverifiedResults(t *testing.T) {
	pool, h := refundFixture(t)
	ctx := context.Background()
	for _, tc := range []struct {
		body   string
		signed bool
	}{
		{"TransactionId=456&PaymentTransactionId=123&Amount=123.45", false},
		{"TransactionId=456&PaymentTransactionId=123&Amount=1.00", true},
		{"TransactionId=456&PaymentTransactionId=123&Amount=123.45&Status=Declined", true},
		{"TransactionId=456&PaymentTransactionId=999&Amount=123.45", true},
	} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if tc.signed {
			m := hmac.New(sha256.New, []byte("fixture-secret"))
			m.Write([]byte(tc.body))
			r.Header.Set("Content-HMAC", base64.StdEncoding.EncodeToString(m.Sum(nil)))
		}
		w := httptest.NewRecorder()
		h.Refund(w, r)
		if w.Body.String() != "{\"code\":13}\n" {
			t.Fatalf("unverified refund accepted: %s", w.Body.String())
		}
	}
	var status string
	pool.QueryRow(ctx, "SELECT payment_status FROM orders WHERE id=1").Scan(&status)
	if status != "paid" {
		t.Fatalf("invalid callback changed order: %s", status)
	}
}

// Покупатель заплатил дважды: возвращается только лишний платёж, заказ остаётся оплаченным.
func TestExtraPaymentRefundsOnlyItself(t *testing.T) {
	pool, h := refundFixture(t)
	ctx := context.Background()
	pool.Exec(ctx, "UPDATE orders SET status='new', payment_status='paid' WHERE id=1")
	o := &orderRow{id: 1, total: 123.45, status: "new", payStatus: "paid"}
	// Повтор уведомления о первом платеже ничего не меняет, второй платёж — лишний.
	for _, tx := range []string{"123", "124", "124"} {
		if err := h.record(ctx, o, tx, 123.45, true); err != nil {
			t.Fatal(err)
		}
	}
	var state, refunded string
	pool.QueryRow(ctx, "SELECT payment_status FROM orders WHERE id=1").Scan(&state)
	if err := pool.QueryRow(ctx, "SELECT string_agg(p.provider_tx_id, ',') FROM payment_refunds r JOIN payments p ON p.id=r.payment_id").Scan(&refunded); err != nil {
		t.Fatal(err)
	}
	if state != "paid" || refunded != "124" {
		t.Fatalf("статус %s, к возврату %q", state, refunded)
	}
}
