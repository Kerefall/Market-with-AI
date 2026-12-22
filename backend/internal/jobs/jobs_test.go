package jobs

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"shopai/internal/db"
	"shopai/internal/notify"
	"shopai/internal/payment"
	"shopai/migrations"
)

const secret = "test-secret-0123456789"

func call(h http.Handler, method, authorization string) int {
	r := httptest.NewRequest(method, "/internal/jobs", nil)
	if authorization != "" {
		r.Header.Set("Authorization", authorization)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

func TestHandlerRequiresSecret(t *testing.T) {
	// Пул не задан: если проверка пропустит запрос, тест упадёт.
	for _, a := range []string{"", "Bearer ", "Bearer wrong", secret} {
		if code := call(Runner{}.Handler(secret), http.MethodPost, a); code != http.StatusUnauthorized {
			t.Errorf("Authorization %q: код %d", a, code)
		}
	}
	if code := call(Runner{}.Handler(""), http.MethodPost, "Bearer "); code != http.StatusUnauthorized {
		t.Errorf("пустой секрет: код %d", code)
	}
}

func TestHandlerRunsQueues(t *testing.T) {
	url := os.Getenv("PAYMENT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("PAYMENT_TEST_DATABASE_URL не задан")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("jobs_fixture_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	pc, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	pc.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})
	migs, err := db.LoadMigrations(migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range migs {
		if m.Version == 2 { // демо-данные
			continue
		}
		if _, err = pool.Exec(ctx, m.SQL); err != nil {
			t.Fatalf("%s: %v", m.Name, err)
		}
	}
	if _, err = pool.Exec(ctx, `INSERT INTO users(email,password_hash,role_id) VALUES('jobs@example.test','x',1);
		INSERT INTO shops(owner_id,name,status) VALUES(1,'Jobs','approved');
		INSERT INTO orders(shop_id,number,customer_name,customer_phone,customer_email,delivery_address,total_amount,status,payment_status,created_at)
		VALUES(1,'ORD-old','X','79000000000','b@example.test','X',10,'new','unpaid',now()-interval '2 hours'),
		      (1,'ORD-fresh','X','79000000000','b@example.test','X',10,'new','unpaid',now()),
		      (1,'ORD-refund','X','79000000000','b@example.test','X',10,'cancelled','paid',now());
		INSERT INTO products(shop_id,name,price,stock) VALUES(1,'P',10,1);
		INSERT INTO stock_movements(shop_id,product_id,delta,kind,note) VALUES(1,1,-1,'reserve','Заказ ORD-old');
		INSERT INTO payments(order_id,amount,status,provider,provider_tx_id) VALUES(3,10,'success','cloudpayments_demo','demo');
		INSERT INTO email_outbox(to_email,subject,body) VALUES('b@example.test','s','b');
		INSERT INTO email_outbox(to_email,subject,body,sent_at,created_at) VALUES('b@example.test','старое','b',now()-interval '90 days',now()-interval '90 days')`); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = payment.QueueRefund(ctx, tx, 3); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	refunds := payment.NewHandler(pool, "", "")
	refunds.EnablePublicDemo(true)
	h := Runner{Pool: pool, Mailer: notify.LogMailer{}, Refunds: refunds, OrderTimeout: time.Hour, RetentionDays: 30}.Handler(secret)

	value := func(sql string) (v string) {
		t.Helper()
		if err := pool.QueryRow(ctx, sql).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if code := call(h, http.MethodPost, "Bearer "+secret); code != http.StatusOK {
		t.Fatalf("POST: код %d", code)
	}
	for sql, want := range map[string]string{
		"SELECT status FROM orders WHERE number='ORD-old'":               "cancelled",
		"SELECT status FROM orders WHERE number='ORD-fresh'":             "new",
		"SELECT status FROM payment_refunds WHERE order_id=3":            "succeeded",
		"SELECT count(*)::text FROM email_outbox WHERE sent_at IS NULL":  "0",
		"SELECT count(*)::text FROM email_outbox WHERE subject='старое'": "1", // POST не чистит
	} {
		if got := value(sql); got != want {
			t.Errorf("%s = %s, ожидалось %s", sql, got, want)
		}
	}
	if code := call(h, http.MethodGet, "Bearer "+secret); code != http.StatusOK {
		t.Fatalf("GET: код %d", code)
	}
	if got := value("SELECT count(*)::text FROM email_outbox WHERE subject='старое'"); got != "0" {
		t.Errorf("GET должен удалить старые письма, осталось %s", got)
	}
}
