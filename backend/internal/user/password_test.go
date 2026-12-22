package user

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"shopai/internal/auth"
)

const testSecret = "fixture-jwt-secret-32-characters"

func TestPasswordFlows(t *testing.T) {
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
	schema := fmt.Sprintf("password_fixture_%d", time.Now().UnixNano())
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
	for _, name := range []string{"0001_init.up.sql", "0004_frontend.up.sql", "0006_connected_ui.up.sql", "0011_email_outbox.up.sql", "0012_password_reset.up.sql", "0014_store_merchandising.up.sql"} {
		sql, err := os.ReadFile(filepath.Join("..", "..", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("migration %s: %v", name, err)
		}
	}

	t.Run("пустой магазин и атомарная регистрация", func(t *testing.T) {
		repo := NewRepository(pool)
		buyer, err := repo.Create(ctx, "empty-buyer@example.test", "fixture", "buyer")
		if err != nil {
			t.Fatal(err)
		}
		var count int
		if err = pool.QueryRow(ctx, "SELECT count(*) FROM shops WHERE owner_id=$1", buyer.ID).Scan(&count); err != nil || count != 0 {
			t.Fatalf("магазин покупателя: %d, %v", count, err)
		}
		seller, err := repo.Create(ctx, "empty-seller@example.test", "fixture", "seller")
		if err != nil {
			t.Fatal(err)
		}
		var shopID int64
		var name, status string
		if err = pool.QueryRow(ctx, "SELECT id, name, status FROM shops WHERE owner_id=$1", seller.ID).Scan(&shopID, &name, &status); err != nil {
			t.Fatal(err)
		}
		if name != "Мой магазин" || status != "pending" {
			t.Fatalf("магазин: %s %s", name, status)
		}
		for _, table := range []string{"products", "orders"} {
			if err = pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE shop_id=$1", shopID).Scan(&count); err != nil || count != 0 {
				t.Fatalf("%s: %d, %v", table, count, err)
			}
		}
		if _, err = repo.Create(ctx, seller.Email, "fixture", "seller"); !errors.Is(err, ErrEmailTaken) {
			t.Fatalf("дубликат: %v", err)
		}
		if err = pool.QueryRow(ctx, "SELECT count(*) FROM shops WHERE owner_id=$1", seller.ID).Scan(&count); err != nil || count != 1 {
			t.Fatalf("дублирование магазина: %d %v", count, err)
		}
		if _, err = pool.Exec(ctx, "ALTER TABLE shops ADD CONSTRAINT fixture_shop_failure CHECK (name <> 'Мой магазин') NOT VALID"); err != nil {
			t.Fatal(err)
		}
		if _, err = repo.Create(ctx, "rollback@example.test", "fixture", "seller"); err == nil {
			t.Fatal("ожидалась ошибка создания магазина")
		}
		if _, err = pool.Exec(ctx, "ALTER TABLE shops DROP CONSTRAINT fixture_shop_failure"); err != nil {
			t.Fatal(err)
		}
		if err = pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE email='rollback@example.test'").Scan(&count); err != nil || count != 0 {
			t.Fatalf("регистрация должна откатиться целиком: %d %v", count, err)
		}
	})

	h := NewHandler(NewService(NewRepository(pool), testSecret))
	r := chi.NewRouter()
	r.Post("/register", h.Register)
	r.Post("/login", h.Login)
	r.Post("/forgot", h.ForgotPassword)
	r.Post("/reset", h.ResetPassword)
	r.Group(func(r chi.Router) {
		r.Use(auth.Authenticate(testSecret), auth.ValidateUser(pool))
		r.Get("/me", h.Me)
		r.Post("/me/password", h.ChangePassword)
	})
	call := func(method, path, token string, body any) (int, map[string]any) {
		t.Helper()
		var rd *strings.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = strings.NewReader(string(b))
		} else {
			rd = strings.NewReader("")
		}
		req := httptest.NewRequest(method, path, rd)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	login := func(password string) (int, string) {
		code, out := call("POST", "/login", "", map[string]string{"email": "Buyer@Example.test", "password": password})
		tok, _ := out["token"].(string)
		return code, tok
	}
	lastResetToken := func() string {
		t.Helper()
		var body string
		if err := pool.QueryRow(ctx, "SELECT body FROM email_outbox WHERE subject='Восстановление пароля' ORDER BY id DESC LIMIT 1").Scan(&body); err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`token=([A-Za-z0-9_-]+)`).FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("в письме нет ссылки:\n%s", body)
		}
		return m[1]
	}

	if code, _ := call("POST", "/register", "", map[string]string{"email": "buyer@example.test", "password": "old-password", "role": "buyer"}); code != 201 {
		t.Fatalf("register: %d", code)
	}
	_, oldToken := login("old-password")
	if code, _ := call("GET", "/me", oldToken, nil); code != 200 {
		t.Fatalf("старый токен до сброса: %d", code)
	}

	// Неизвестный email: тот же ответ, письма нет.
	if code, _ := call("POST", "/forgot", "", map[string]string{"email": "nobody@example.test"}); code != 202 {
		t.Fatalf("forgot unknown: %d", code)
	}
	var mails int
	pool.QueryRow(ctx, "SELECT count(*) FROM email_outbox").Scan(&mails)
	if mails != 0 {
		t.Fatal("для неизвестного email письма быть не должно")
	}

	if code, _ := call("POST", "/forgot", "", map[string]string{"email": "BUYER@example.test"}); code != 202 {
		t.Fatalf("forgot: %d", code)
	}
	token := lastResetToken()
	var stored string
	pool.QueryRow(ctx, "SELECT token_hash FROM password_reset_tokens").Scan(&stored)
	if stored == token || len(stored) != 64 {
		t.Fatal("в БД должен храниться только хеш токена")
	}

	if code, _ := call("POST", "/reset", "", map[string]string{"token": token, "password": "short"}); code != 400 {
		t.Fatalf("короткий пароль: %d", code)
	}
	if code, _ := call("POST", "/reset", "", map[string]string{"token": "wrong", "password": "new-password-1"}); code != 400 {
		t.Fatalf("чужой токен: %d", code)
	}
	if code, out := call("POST", "/reset", "", map[string]string{"token": token, "password": "new-password-1"}); code != 200 {
		t.Fatalf("reset: %d %v", code, out)
	}
	if code, _ := call("POST", "/reset", "", map[string]string{"token": token, "password": "new-password-2"}); code != 400 {
		t.Fatalf("ссылка должна быть одноразовой: %d", code)
	}
	if code, _ := call("GET", "/me", oldToken, nil); code != 401 {
		t.Fatalf("после сброса старый токен должен быть недействителен: %d", code)
	}
	if code, _ := login("old-password"); code != 401 {
		t.Fatalf("старый пароль: %d", code)
	}
	code, tok := login("new-password-1")
	if code != 200 {
		t.Fatalf("новый пароль: %d", code)
	}
	var changedMails int
	pool.QueryRow(ctx, "SELECT count(*) FROM email_outbox WHERE subject='Пароль изменён'").Scan(&changedMails)
	if changedMails != 1 {
		t.Fatalf("письмо «Пароль изменён»: %d", changedMails)
	}

	// Просроченная ссылка.
	call("POST", "/forgot", "", map[string]string{"email": "buyer@example.test"})
	expired := lastResetToken()
	pool.Exec(ctx, "UPDATE password_reset_tokens SET expires_at = now() - interval '1 minute'")
	if code, _ := call("POST", "/reset", "", map[string]string{"token": expired, "password": "new-password-3"}); code != 400 {
		t.Fatalf("просроченная ссылка: %d", code)
	}

	// Смена пароля по текущему: ошибка — 400 (не 401), успех — новый рабочий токен, старый недействителен.
	if code, _ := call("POST", "/me/password", tok, map[string]string{"current_password": "wrong", "new_password": "new-password-4"}); code != 400 {
		t.Fatalf("неверный текущий пароль: %d", code)
	}
	code, out := call("POST", "/me/password", tok, map[string]string{"current_password": "new-password-1", "new_password": "new-password-4"})
	if code != 200 {
		t.Fatalf("смена пароля: %d %v", code, out)
	}
	fresh, _ := out["token"].(string)
	if code, _ := call("GET", "/me", tok, nil); code != 401 {
		t.Fatalf("токен до смены должен перестать работать: %d", code)
	}
	if code, _ := call("GET", "/me", fresh, nil); code != 200 {
		t.Fatalf("новый токен: %d", code)
	}
	if strings.Contains(fmt.Sprint(out["user"]), "token_version") {
		t.Fatal("версия токена не должна попадать в ответ")
	}
}
