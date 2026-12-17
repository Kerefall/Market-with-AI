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
	"shopai/migrations"
)

func TestStoreMerchandisingFlow(t *testing.T) {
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
	schema := fmt.Sprintf("merch_fixture_%d", time.Now().UnixNano())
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
	entries, err := migrations.FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".sql") || strings.HasSuffix(entry.Name(), ".down.sql") {
			continue
		}
		sql, e := migrations.FS.ReadFile(entry.Name())
		if e != nil {
			t.Fatal(e)
		}
		if _, e = pool.Exec(ctx, string(sql)); e != nil {
			t.Fatalf("%s: %v", entry.Name(), e)
		}
	}
	router := NewRouter(pool, &config.Config{JWTSecret: "merchandising-fixture-secret-32", CORSOrigin: "*"})
	call := func(method, path, token string, body any, want int) any {
		t.Helper()
		data, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "/api"+path, strings.NewReader(string(data)))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: %d вместо %d, %s", method, path, rec.Code, want, rec.Body.String())
		}
		if rec.Code == 204 {
			return nil
		}
		var out any
		if e := json.Unmarshal(rec.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	signup := func(email string) (string, int64) {
		t.Helper()
		body := map[string]any{"email": email, "password": "fixture-password", "role": "seller"}
		call("POST", "/auth/register", "", body, 201)
		token := call("POST", "/auth/login", "", body, 200).(map[string]any)["token"].(string)
		sid := int64(call("GET", "/shop", token, nil, 200).(map[string]any)["id"].(float64))
		if _, e := pool.Exec(ctx, "UPDATE shops SET status='approved' WHERE id=$1", sid); e != nil {
			t.Fatal(e)
		}
		return token, sid
	}
	owner, sid := signup("merch-owner@example.test")
	other, otherSID := signup("merch-other@example.test")
	product := func(token, name string, category int, price int) int64 {
		t.Helper()
		p := call("POST", "/seller/products", token, map[string]any{"name": name, "category_id": category, "price": price, "stock": 20}, 201).(map[string]any)
		id := int64(p["id"].(float64))
		if _, e := pool.Exec(ctx, "UPDATE products SET status='published' WHERE id=$1", id); e != nil {
			t.Fatal(e)
		}
		return id
	}
	pid := product(owner, "Товар со скидкой", 1, 100)
	second := product(owner, "Другой товар", 4, 120)
	foreign := product(other, "Чужой товар", 2, 75)
	path := fmt.Sprintf("/catalog/products/%d", pid)
	price := func(want float64) {
		t.Helper()
		p := call("GET", path, "", nil, 200).(map[string]any)
		if p["price"] != want {
			t.Fatalf("цена: %v вместо %v", p["price"], want)
		}
	}
	now := time.Now()
	past := now.Add(-time.Hour).Format(time.RFC3339)
	future := now.Add(time.Hour).Format(time.RFC3339)
	end := now.Add(2 * time.Hour).Format(time.RFC3339)
	discount := map[string]any{"name": "Скидка", "product_ids": []int64{pid}, "discount_percent": 10, "starts_at": future, "ends_at": end, "active": true}
	d := call("POST", "/seller/discounts", owner, discount, 200).(map[string]any)
	did := int64(d["id"].(float64))
	price(100)
	discount["starts_at"] = past
	call("PATCH", fmt.Sprintf("/seller/discounts/%d", did), owner, discount, 200)
	price(90)
	discount["discount_percent"] = 20
	best := call("POST", "/seller/discounts", owner, discount, 200).(map[string]any)
	price(80)
	call("PATCH", fmt.Sprintf("/seller/discounts/%d", did), other, discount, 404)
	invalid := map[string]any{"name": "Чужие товары", "product_ids": []int64{foreign}, "discount_percent": 10, "starts_at": past, "ends_at": end, "active": true}
	call("POST", "/seller/discounts", owner, invalid, 400)
	filtered := call("GET", fmt.Sprintf("/catalog/products?shop_id=%d&max_price=85&in_stock=all", sid), "", nil, 200).(map[string]any)["items"].([]any)
	if len(filtered) != 1 || int64(filtered[0].(map[string]any)["id"].(float64)) != pid {
		t.Fatal("ценовой фильтр не учитывает скидку")
	}
	categories := call("GET", fmt.Sprintf("/catalog/categories?shop_id=%d", sid), "", nil, 200).([]any)
	if len(categories) != 2 {
		t.Fatalf("пустые категории не скрыты: %d", len(categories))
	}
	col := map[string]any{"name": "Подборка", "description": "Описание", "product_ids": []int64{pid}, "active": true}
	collection := call("POST", "/seller/collections", owner, col, 200).(map[string]any)
	cid := int64(collection["id"].(float64))
	call("PATCH", fmt.Sprintf("/seller/collections/%d", cid), other, col, 404)
	publicPath := fmt.Sprintf("/catalog/shops/%d/collections", sid)
	if len(call("GET", publicPath, "", nil, 200).([]any)) != 1 {
		t.Fatal("подборка не появилась")
	}
	selected := call("GET", fmt.Sprintf("/catalog/products?shop_id=%d&collection_id=%d&in_stock=all", sid, cid), "", nil, 200).(map[string]any)["items"].([]any)
	if len(selected) != 1 {
		t.Fatal("фильтр подборки не ограничивает товары")
	}
	col["active"] = false
	call("PATCH", fmt.Sprintf("/seller/collections/%d", cid), owner, col, 200)
	if len(call("GET", publicPath, "", nil, 200).([]any)) != 0 {
		t.Fatal("выключенная подборка видна")
	}
	images := map[string]any{"hero_image_url": "/api/uploads/fixture-hero.png", "footer_image_url": "/api/uploads/fixture-footer.png"}
	call("PATCH", "/shop", owner, images, 200)
	shop := call("GET", fmt.Sprintf("/catalog/shops/%d", sid), "", nil, 200).(map[string]any)
	if shop["hero_image_url"] != images["hero_image_url"] || shop["footer_image_url"] != images["footer_image_url"] {
		t.Fatal("изображения магазина не сохранились")
	}
	call("PATCH", "/shop", owner, map[string]any{"description": "Новое описание"}, 200)
	saved := call("GET", "/shop", owner, nil, 200).(map[string]any)
	if saved["hero_image_url"] != images["hero_image_url"] {
		t.Fatal("изображение потерялось при частичном обновлении")
	}
	order := map[string]any{"customer_name": "Проверка", "customer_phone": "79000000000", "customer_email": "fixture-buyer@example.test", "delivery_address": "Пункт выдачи", "delivery_method": "pickup", "items": []map[string]any{{"product_id": pid, "quantity": 1}}}
	created := call("POST", "/orders", "", order, 201).(map[string]any)["orders"].([]any)[0].(map[string]any)
	if created["total_amount"] != float64(80) {
		t.Fatalf("заказ не учёл скидку: %v", created["total_amount"])
	}
	oid := int64(created["id"].(float64))
	details := call("GET", fmt.Sprintf("/seller/orders/%d", oid), owner, nil, 200).(map[string]any)
	if len(details["items"].([]any)) != 1 || details["customer_name"] != "Проверка" {
		t.Fatal("нет подробностей заказа продавца")
	}
	call("GET", fmt.Sprintf("/seller/orders/%d", oid), other, nil, 404)
	if _, err = pool.Exec(ctx, `UPDATE products SET stock=20,variant_rows='[{"id":"fixture-variant","color":"Зелёный","size":"L","price":200,"stock":20,"sku":"VAR"}]'::jsonb WHERE id=$1`, pid); err != nil {
		t.Fatal(err)
	}
	public := call("GET", path, "", nil, 200).(map[string]any)
	if public["variant_rows"].([]any)[0].(map[string]any)["price"] != float64(160) {
		t.Fatal("скидка не применяется к варианту")
	}
	promo := map[string]any{"name": "Дополнительная скидка", "code": "EXTRA10", "discount_percent": 10, "min_amount": 0, "starts_at": past, "ends_at": end, "usage_limit": 10, "active": true}
	call("POST", "/seller/promotions", owner, promo, 200)
	items := []map[string]any{{"product_id": pid, "variant_id": "fixture-variant", "quantity": 1}}
	quote := call("POST", "/promotions/quote", "", map[string]any{"shop_id": sid, "code": "EXTRA10", "items": items}, 200).(map[string]any)
	if quote["total"] != float64(144) {
		t.Fatalf("предпросмотр цены с вариантом и промокодом: %v", quote)
	}
	order["items"] = items
	order["promo_code"] = "EXTRA10"
	created = call("POST", "/orders", "", order, 201).(map[string]any)["orders"].([]any)[0].(map[string]any)
	if created["total_amount"] != quote["total"] {
		t.Fatal("оформление и предпросмотр дают разные суммы")
	}
	discount["active"] = false
	call("PATCH", fmt.Sprintf("/seller/discounts/%d", int64(best["id"].(float64))), owner, discount, 200)
	discount["ends_at"] = now.Add(-time.Minute).Format(time.RFC3339)
	discount["active"] = true
	call("PATCH", fmt.Sprintf("/seller/discounts/%d", did), owner, discount, 200)
	price(100)
	call("DELETE", fmt.Sprintf("/seller/collections/%d", cid), owner, nil, 204)
	_ = second
	_ = otherSID
}
