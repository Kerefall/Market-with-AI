package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"shopai/internal/config"
)

func TestComplaintsAndSessions(t *testing.T) {
	pool, call := apiFixture(t, &config.Config{JWTSecret: "complaint-fixture-secret-32", CORSOrigin: "*"})
	type m = map[string]any
	login := func(email, password string) string {
		return call("POST", "/auth/login", "", m{"email": email, "password": password}, 200).(m)["token"].(string)
	}
	var product, shop int64
	if err := pool.QueryRow(context.Background(), `SELECT p.id, p.shop_id FROM products p JOIN shops s ON s.id=p.shop_id
		WHERE p.status='published' AND NOT p.is_hidden AND s.status='approved' AND p.deleted_at IS NULL ORDER BY p.id LIMIT 1`).Scan(&product, &shop); err != nil {
		t.Fatal(err)
	}
	call("POST", "/auth/register", "", m{"email": "complain@example.test", "password": fixturePassword, "role": "buyer"}, 201)
	buyer, admin := login("complain@example.test", fixturePassword), login("admin@shop.test", "admin12345")

	call("POST", "/complaints", "", m{"kind": "product", "id": product, "reason": "other"}, 400)
	call("POST", "/complaints", "", m{"kind": "user", "id": 1, "reason": "fake"}, 400)
	call("POST", "/complaints", "", m{"kind": "product", "id": 999999, "reason": "fake"}, 404)
	complaint := m{"kind": "product", "id": product, "reason": "fake", "comment": "Подделка"}
	call("POST", "/complaints", buyer, complaint, 201)
	call("POST", "/complaints", buyer, complaint, 201) // повтор не создаёт вторую
	call("POST", "/complaints", "", complaint, 201)
	call("POST", "/complaints", "", m{"kind": "shop", "id": shop, "reason": "fraud"}, 201)

	call("GET", "/admin/complaints", buyer, nil, 403)
	list := call("GET", "/admin/complaints", admin, nil, 200).([]any)
	if len(list) != 3 || list[0].(m)["kind"] != "shop" || list[2].(m)["author"] != "complain@example.test" {
		t.Fatalf("жалобы: %v", list)
	}
	path := func(i int) string { return fmt.Sprintf("/admin/complaints/%.0f", list[i].(m)["id"]) }
	call("PATCH", path(0), admin, m{"status": "dismissed"}, 200)
	call("GET", fmt.Sprintf("/catalog/shops/%d", shop), "", nil, 200)
	call("PATCH", path(1), admin, m{"status": "accepted"}, 400)
	call("PATCH", path(1), admin, m{"status": "accepted", "reason": "Подделка"}, 200)
	call("GET", fmt.Sprintf("/catalog/products/%d", product), "", nil, 404)
	call("PATCH", path(2), admin, m{"status": "accepted", "reason": "Подделка"}, 409) // решена вместе с первой

	call("POST", "/me/sessions/revoke", buyer, nil, 204)
	call("GET", "/me", buyer, nil, 401)
	login("complain@example.test", fixturePassword)
}

// Два экземпляра API делят один счётчик, а удачные входы его не расходуют.
func TestLoginLimitIsShared(t *testing.T) {
	cfg := &config.Config{JWTSecret: "limit-fixture-secret-32-chars", CORSOrigin: "*", RateLimit: true, IPRateLimit: true}
	pool, _ := apiFixture(t, cfg)
	apis := []http.Handler{NewRouter(pool, cfg), NewRouter(pool, cfg)}
	try := func(api http.Handler, password string) int {
		req := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(`{"email":"admin@shop.test","password":"`+password+`"}`))
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		return rec.Code
	}
	for range 15 {
		if code := try(apis[0], "admin12345"); code != 200 {
			t.Fatalf("удачный вход: %d", code)
		}
	}
	var mu sync.Mutex
	codes := map[int]int{}
	var wg sync.WaitGroup
	for i := range 30 {
		wg.Go(func() {
			code := try(apis[i%2], "wrong-password")
			mu.Lock()
			codes[code]++
			mu.Unlock()
		})
	}
	wg.Wait()
	// За время проверки может восстановиться одна-две попытки.
	if codes[401] < 10 || codes[401] > 12 || codes[401]+codes[429] != 30 {
		t.Fatalf("ответы: %v", codes)
	}
}
