package notify

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestTemplates(t *testing.T) {
	SetAppURL("https://shop.example/")
	s, b := OrderCreatedBuyer("ORD-1", 1500, []OrderLine{{Name: "Секатор", Quantity: 2, Price: 750}})
	if s != "Заказ ORD-1 оформлен" || !strings.Contains(b, "Секатор × 2 — 1500.00 ₽") || !strings.Contains(b, "https://shop.example/catalog/orders/ORD-1") {
		t.Fatalf("subject %q body:\n%s", s, b)
	}
	if _, b := PasswordReset("a+b/c"); !strings.Contains(b, "https://shop.example/reset-password?token=a%2Bb%2Fc") {
		t.Fatalf("токен в ссылке должен экранироваться:\n%s", b)
	}
	if s, _ := OrderStatusBuyer("ORD-1", "shipped"); s != "Заказ ORD-1: отправлен" {
		t.Fatal(s)
	}
}

type fakeMailer struct {
	sent []Message
	fail error
}

func (f *fakeMailer) Send(_ context.Context, m Message) error {
	if f.fail != nil {
		return f.fail
	}
	f.sent = append(f.sent, m)
	return nil
}

func TestOutbox(t *testing.T) {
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
	schema := fmt.Sprintf("outbox_fixture_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	cfg, _ := pgxpool.ParseConfig(dbURL)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sql, err := os.ReadFile(filepath.Join("..", "..", "migrations", "0011_email_outbox.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, string(sql)); err != nil {
		t.Fatal(err)
	}

	if err := Enqueue(ctx, pool, "not an email", "x", "y"); err != nil {
		t.Fatal(err)
	}
	if err := Enqueue(ctx, pool, " Buyer <buyer@example.test> ", "Тема\r\nBcc: evil@example.test", "Текст"); err != nil {
		t.Fatal(err)
	}
	var queued int
	pool.QueryRow(ctx, "SELECT count(*) FROM email_outbox").Scan(&queued)
	if queued != 1 {
		t.Fatalf("некорректный адрес не должен попадать в очередь: %d", queued)
	}

	// Сбой SMTP: письмо остаётся в очереди с отложенной попыткой.
	down := &fakeMailer{fail: errors.New("smtp down")}
	if n, err := SendPending(ctx, pool, down); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	var attempts int
	var lastErr string
	var delayed bool
	pool.QueryRow(ctx, "SELECT attempts, last_error, next_attempt_at > now() FROM email_outbox").Scan(&attempts, &lastErr, &delayed)
	if attempts != 1 || lastErr != "smtp down" || !delayed {
		t.Fatalf("attempts=%d err=%q delayed=%v", attempts, lastErr, delayed)
	}
	up := &fakeMailer{}
	if n, _ := SendPending(ctx, pool, up); n != 0 {
		t.Fatal("до следующей попытки письмо не отправляется")
	}

	pool.Exec(ctx, "UPDATE email_outbox SET next_attempt_at = now()")
	if n, err := SendPending(ctx, pool, up); err != nil || n != 1 || len(up.sent) != 1 {
		t.Fatalf("повтор: n=%d err=%v sent=%d", n, err, len(up.sent))
	}
	m := up.sent[0]
	if m.To != "buyer@example.test" || m.Subject != "Тема Bcc: evil@example.test" || m.Body != "Текст" {
		t.Fatalf("письмо: %+v (переводы строк в теме должны убираться)", m)
	}
	if n, _ := SendPending(ctx, pool, up); n != 0 {
		t.Fatal("отправленное письмо не должно уходить повторно")
	}

	// После MaxAttempts неудач письмо больше не пробуем.
	Enqueue(ctx, pool, "x@example.test", "s", "b")
	pool.Exec(ctx, "UPDATE email_outbox SET attempts = $1 WHERE sent_at IS NULL", MaxAttempts)
	if n, _ := SendPending(ctx, pool, up); n != 0 {
		t.Fatal("исчерпавшее попытки письмо не отправляется")
	}
}
