package cleanup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRun(t *testing.T) {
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
	schema := fmt.Sprintf("cleanup_fixture_%d", time.Now().UnixNano())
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
	for _, name := range []string{"0001_init.up.sql", "0004_frontend.up.sql", "0006_connected_ui.up.sql", "0008_checkout_requests.up.sql", "0011_email_outbox.up.sql", "0012_password_reset.up.sql", "0014_store_merchandising.up.sql", "0019_complaints_and_shared_limits.up.sql", "0020_costs_inbox.up.sql"} {
		sql, err := os.ReadFile(filepath.Join("..", "..", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("migration %s: %v", name, err)
		}
	}
	for _, q := range []string{
		"INSERT INTO users(email,password_hash,role_id) VALUES('u@example.test','x',1)",
		`INSERT INTO password_reset_tokens(token_hash,user_id,expires_at) VALUES
			('expired',1,now()-interval '1 minute'), ('live',1,now()+interval '1 hour')`,
		`INSERT INTO email_outbox(subject,to_email,body,sent_at,attempts,created_at) VALUES
			('old-sent','a@example.test','',now()-interval '40 days',1,now()-interval '40 days'),
			('new-sent','a@example.test','',now()-interval '1 day',1,now()-interval '1 day'),
			('old-failed','a@example.test','',NULL,8,now()-interval '40 days'),
			('old-retrying','a@example.test','',NULL,3,now()-interval '40 days')`,
		`INSERT INTO checkout_requests(id,fingerprint,order_ids,created_at) VALUES
			('11111111-1111-4111-8111-111111111111','x','{}',now()-interval '40 days'),
			('22222222-2222-4222-8222-222222222222','x','{}',now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}

	deleted, err := Run(ctx, pool, 30)
	if err != nil {
		t.Fatal(err)
	}
	if deleted["ссылки сброса пароля"] != 1 || deleted["письма"] != 2 || deleted["ключи повторного оформления"] != 1 {
		t.Fatalf("удалено: %v", deleted)
	}
	var left string
	pool.QueryRow(ctx, "SELECT string_agg(subject, ',' ORDER BY subject) FROM email_outbox").Scan(&left)
	if left != "new-sent,old-retrying" {
		t.Fatalf("остались письма %q: свежие и ещё не отправленные удалять нельзя", left)
	}
	var token string
	pool.QueryRow(ctx, "SELECT string_agg(token_hash, ',') FROM password_reset_tokens").Scan(&token)
	if token != "live" {
		t.Fatalf("остались ссылки %q", token)
	}
	if again, _ := Run(ctx, pool, 30); again["письма"] != 0 {
		t.Fatalf("повторная очистка: %v", again)
	}
}
