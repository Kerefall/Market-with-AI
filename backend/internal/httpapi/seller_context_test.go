package httpapi

import (
	"context"
	"strings"
	"testing"

	"shopai/internal/config"
)

func TestSellerAssistantKnowsProductsAndPublicShops(t *testing.T) {
	pool, call := apiFixture(t, &config.Config{JWTSecret: "seller-context-fixture-secret", CORSOrigin: "*"})
	type m = map[string]any
	ctx := context.Background()
	var name string
	if err := pool.QueryRow(ctx, `UPDATE products SET stock = 2 WHERE id = (SELECT p.id FROM products p JOIN shops s ON s.id = p.shop_id
		JOIN users u ON u.id = s.owner_id WHERE u.email = 'home@shop.test' AND p.deleted_at IS NULL ORDER BY p.id LIMIT 1) RETURNING name`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	token := call("POST", "/auth/login", "", m{"email": "home@shop.test", "password": "seller12345"}, 200).(m)["token"].(string)
	reply := call("POST", "/ai/chat", token, m{"message": "Что заканчивается?"}, 200).(m)["content"].(string)
	if !strings.Contains(reply, "Заканчиваются: "+name+" (2 шт.)") || !strings.Contains(reply, "Лучше всего за 30 дней") {
		t.Fatalf("ответ: %s", reply)
	}

	// Заказы продавца идут от новых к старым, даже если номера в базе идут иначе.
	last := ""
	for _, order := range call("GET", "/seller/orders", token, nil, 200).(m)["items"].([]any) {
		created := order.(m)["created_at"].(string)
		if last != "" && created > last {
			t.Fatalf("заказ от %s после заказа от %s", created, last)
		}
		last = created
	}

	shops := call("GET", "/catalog/shops", "", nil, 200).([]any)
	if len(shops) == 0 || shops[0].(m)["products_count"].(float64) < 1 || shops[0].(m)["image_url"] == "" {
		t.Fatalf("магазины: %v", shops)
	}
	id := shops[0].(m)["id"]
	if _, err := pool.Exec(ctx, "UPDATE shops SET status = 'blocked' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if left := call("GET", "/catalog/shops", "", nil, 200).([]any); len(left) != len(shops)-1 {
		t.Fatalf("заблокированный магазин в списке: %v", left)
	}
}
