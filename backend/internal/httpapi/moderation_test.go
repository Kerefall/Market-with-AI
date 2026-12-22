package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shopai/internal/config"
)

const fixturePassword = "fixture-password"

func TestModerationFlow(t *testing.T) {
	pool, call := apiFixture(t, &config.Config{JWTSecret: "moderation-fixture-secret-32", CORSOrigin: "*"})
	ctx := context.Background()
	type m = map[string]any
	login := func(email, password string) string {
		return call("POST", "/auth/login", "", m{"email": email, "password": password}, 200).(m)["token"].(string)
	}
	id := func(v any) int64 { return int64(v.(m)["id"].(float64)) }
	admin := login("admin@shop.test", "admin12345")
	call("POST", "/auth/register", "", m{"email": "mod-seller@example.test", "password": fixturePassword, "role": "seller"}, 201)
	seller := login("mod-seller@example.test", fixturePassword)

	// Отклонённый магазин после исправления снова попадает на проверку, заблокированный — нет.
	sid := id(call("GET", "/shop", seller, nil, 200))
	shopPath, publicShop := fmt.Sprintf("/admin/shops/%d/moderate", sid), fmt.Sprintf("/catalog/shops/%d", sid)
	call("POST", shopPath, admin, m{"decision": "rejected", "reason": "Нет описания"}, 200)
	if s := call("PATCH", "/shop", seller, m{"description": "Есть описание"}, 200).(m); s["status"] != "pending" {
		t.Fatalf("после исправления: %v", s["status"])
	}
	call("PATCH", fmt.Sprintf("/admin/shops/%d/status", sid), admin, m{"status": "blocked", "reason": "Проверка"}, 200)
	if s := call("PATCH", "/shop", seller, m{"description": "Другое описание"}, 200).(m); s["status"] != "blocked" {
		t.Fatalf("блокировка снялась правкой: %v", s["status"])
	}
	call("POST", shopPath, admin, m{"decision": "approved"}, 200)

	// Правки одобренного магазина ждут проверки, покупатели видят прежнее.
	call("PATCH", "/shop", seller, m{"logo_url": "https://tracker.example/logo.png"}, 400)
	s := call("PATCH", "/shop", seller, m{"name": "Новое имя"}, 200).(m)
	if s["name"] == "Новое имя" || s["pending_changes"].(m)["name"] != "Новое имя" || s["status"] != "approved" {
		t.Fatalf("правка магазина: %v", s)
	}
	seen := s["content_version"]
	call("PATCH", "/shop", seller, m{"name": "Подменённое имя"}, 200)
	call("POST", shopPath, admin, m{"decision": "approved", "version": seen}, 409)
	call("POST", shopPath, admin, m{"decision": "rejected", "reason": "Плохое имя"}, 200)
	if p := call("GET", publicShop, "", nil, 200).(m); p["name"] == "Подменённое имя" || p["pending_changes"] != nil {
		t.Fatalf("отклонённые правки: %v", p)
	}
	if s = call("GET", "/shop", seller, nil, 200).(m); s["changes_reason"] != "Плохое имя" {
		t.Fatalf("причина: %v", s["changes_reason"])
	}
	call("PATCH", "/shop", seller, m{"name": "Хорошее имя"}, 200)
	call("POST", shopPath, admin, m{"decision": "approved"}, 200)
	if p := call("GET", publicShop, "", nil, 200).(m); p["name"] != "Хорошее имя" {
		t.Fatalf("одобренная правка: %v", p["name"])
	}

	// Товар: чужие картинки, черновик, версия, правка подробностей.
	call("POST", "/seller/products", seller, m{"name": "Лейка", "price": 100, "stock": 18, "images": []string{"https://evil.example/a.png"}}, 400)
	pid := id(call("POST", "/seller/products", seller, m{"name": "Лейка", "price": 100, "stock": 18, "status": "draft"}, 201))
	sellerProduct, moderate, public := fmt.Sprintf("/seller/products/%d", pid), fmt.Sprintf("/admin/products/%d/moderate", pid), fmt.Sprintf("/catalog/products/%d", pid)
	call("POST", moderate, admin, m{"decision": "published"}, 409)
	call("PATCH", sellerProduct, seller, m{"status": "pending"}, 200)
	item := call("GET", fmt.Sprintf("/admin/products?id=%d", pid), admin, nil, 200).([]any)[0].(m)
	call("PATCH", sellerProduct, seller, m{"details": "Пишите на сайт"}, 200)
	call("POST", moderate, admin, m{"decision": "published", "version": item["content_version"]}, 409)
	call("POST", moderate, admin, m{"decision": "published", "version": item["content_version"].(float64) + 1}, 200)
	call("GET", public, "", nil, 200)

	// Сохранение цены не отменяет продажи, прошедшие за время правки.
	order := m{"customer_name": "Проверка", "customer_phone": "79000000000", "customer_email": "b@example.test", "delivery_address": "Пункт", "delivery_method": "pickup",
		"items": []m{{"product_id": pid, "quantity": 2}}}
	call("POST", "/orders", "", order, 201)
	if p := call("PATCH", sellerProduct, seller, m{"price": 110, "stock": 18, "stock_was": 18}, 200).(m); p["stock"] != float64(16) || p["status"] != "published" {
		t.Fatalf("остаток после продажи: %v, статус %v", p["stock"], p["status"])
	}
	if p := call("PATCH", sellerProduct, seller, m{"brand": "Другой бренд"}, 200).(m); p["status"] != "pending" {
		t.Fatalf("новый бренд без проверки: %v", p["status"])
	}
	call("POST", moderate, admin, m{"decision": "published"}, 200)

	// Подборка.
	col := id(call("POST", "/seller/collections", seller, m{"name": "Подборка", "product_ids": []int64{pid}, "active": true}, 200))
	collections := publicShop + "/collections"
	if n := len(call("GET", collections, "", nil, 200).([]any)); n != 0 {
		t.Fatal("подборка видна до проверки")
	}
	call("PATCH", fmt.Sprintf("/admin/collections/%d", col), admin, m{"status": "published", "version": 1}, 200)
	if n := len(call("GET", collections, "", nil, 200).([]any)); n != 1 {
		t.Fatal("одобренная подборка не видна")
	}

	// Блокировка продавца снимает магазин с продажи и завершает сессии; запрос без полей ничего не меняет.
	uid := id(call("GET", "/me", seller, nil, 200))
	user := fmt.Sprintf("/admin/users/%d", uid)
	call("PATCH", user, admin, m{"is_blocked": true}, 200)
	call("GET", public, "", nil, 404)
	call("GET", publicShop, "", nil, 404)
	call("GET", public+"/reviews", "", nil, 404)
	call("POST", "/orders", "", order, 400)
	if u := call("PATCH", user, admin, m{"role": "seller"}, 200).(m); u["is_blocked"] != true {
		t.Fatal("блокировка снялась запросом без is_blocked")
	}
	call("PATCH", user, admin, m{"is_blocked": false}, 200)
	call("GET", "/me", seller, nil, 401)
	call("GET", public, "", nil, 200)
	var records int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM moderation_records WHERE user_id=$1", uid).Scan(&records); err != nil || records != 2 {
		t.Fatalf("журнал: %d %v", records, err)
	}

	// Смена email требует пароль и завершает прежнюю сессию.
	seller = login("mod-seller@example.test", fixturePassword)
	profile := m{"display_name": "Продавец", "email": "new-seller@example.test", "phone": ""}
	call("PATCH", "/me", seller, profile, 400)
	profile["current_password"] = fixturePassword
	next := call("PATCH", "/me", seller, profile, 200).(m)["token"].(string)
	call("GET", "/me", seller, nil, 401)
	call("GET", "/me", next, nil, 200)
	var warned int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM email_outbox WHERE to_email='mod-seller@example.test' AND subject='Адрес для входа изменён'").Scan(&warned); err != nil || warned != 1 {
		t.Fatalf("письмо на старый адрес: %d %v", warned, err)
	}
}

func TestVerifiedClientIP(t *testing.T) {
	const secret = "fixture-shared-secret"
	limited := func(onVercel bool, headers map[string]string) (string, bool) {
		var ip string
		var ok bool
		h := verifiedIP(secret, onVercel)(realIP(nil)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			ip, ok = clientIPKey(r), hasVerifiedIP(r)
			if r.Header.Get(clientSecretHeader) != "" {
				t.Error("секрет передан дальше")
			}
		})))
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "203.0.113.9:1234"
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		h.ServeHTTP(httptest.NewRecorder(), r)
		return ip, ok
	}
	if ip, ok := limited(true, map[string]string{clientIPHeader: "198.51.100.7", clientSecretHeader: secret, "X-Real-IP": "192.0.2.1"}); !ok || ip != "198.51.100.7" {
		t.Errorf("от сайта: %s %v", ip, ok)
	}
	if ip, ok := limited(true, map[string]string{clientIPHeader: "198.51.100.7", clientSecretHeader: "wrong", "X-Real-IP": "192.0.2.1"}); !ok || ip != "192.0.2.1" {
		t.Errorf("подделка на Vercel: %s %v", ip, ok)
	}
	if ip, ok := limited(false, map[string]string{clientIPHeader: "198.51.100.7", "X-Real-IP": "192.0.2.1"}); ok || ip != "203.0.113.9" {
		t.Errorf("подделка без секрета: %s %v", ip, ok)
	}
	if ip, _ := limited(false, map[string]string{clientIPHeader: "2001:db8:1:2:3::5", clientSecretHeader: secret}); ip != "2001:db8:1:2::/64" {
		t.Errorf("IPv6: %s", ip)
	}
}

func TestEmailKeyMatchesDecoder(t *testing.T) {
	key := func(body string) string {
		return bodyEmailKey("email")(httptest.NewRequest("POST", "/", strings.NewReader(body)))
	}
	for _, body := range []string{`{"email":"a@b.ru"} x`, `{"EMAIL":" A@b.ru "}`, `{"email":"x@y.ru","Email":"a@b.ru"}`} {
		if k := key(body); k != "email:a@b.ru" {
			t.Errorf("%s → %q", body, k)
		}
	}
}
