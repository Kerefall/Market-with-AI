package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"shopai/internal/config"
)

type obj = map[string]any

func login(call func(string, string, string, any, int) any, email, password string) string {
	return call("POST", "/auth/login", "", obj{"email": email, "password": password}, 200).(obj)["token"].(string)
}

func scanOne[T any](t *testing.T, pool *pgxpool.Pool, sql string, args ...any) (v T) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestCostProfitAndForecast(t *testing.T) {
	pool, call := apiFixture(t, &config.Config{JWTSecret: "insights-fixture-secret", CORSOrigin: "*"})
	seller := login(call, "home@shop.test", "seller12345")
	created := call("POST", "/seller/products", seller, obj{"name": "Чайник тестовый", "price": 1000, "stock": 20, "cost": 600.5}, 201).(obj)
	id := int64(created["id"].(float64))
	path := fmt.Sprintf("/seller/products/%d", id)
	if created["cost"] != 600.5 {
		t.Fatalf("себестоимость: %v", created["cost"])
	}
	// Правка без поля cost её сохраняет, null — убирает, отрицательная не принимается.
	if got := call("PATCH", path, seller, obj{"price": 1100}, 200).(obj)["cost"]; got != 600.5 {
		t.Fatalf("после правки цены: %v", got)
	}
	if got := call("PATCH", path, seller, obj{"cost": nil}, 200).(obj)["cost"]; got != nil {
		t.Fatalf("после очистки: %v", got)
	}
	call("PATCH", path, seller, obj{"cost": -1}, 400)
	call("PATCH", path, seller, obj{"cost": 600, "price": 1000}, 200)

	// Покупатель себестоимость не видит ни в каком ответе.
	pool.Exec(context.Background(), "UPDATE products SET status = 'published' WHERE id = $1", id)
	for _, p := range []string{fmt.Sprintf("/catalog/products/%d", id), "/catalog/products?limit=100", fmt.Sprintf("/catalog/products/%d/related", id)} {
		raw, _ := json.Marshal(call("GET", p, "", nil, 200))
		if strings.Contains(string(raw), `"cost"`) {
			t.Fatalf("%s показывает себестоимость", p)
		}
	}

	before := call("GET", "/seller/analytics?days=30", seller, nil, 200).(obj)
	if before["profit"] == nil || before["profit_missing_units"].(float64) != 0 {
		t.Fatalf("прибыль демо-магазина: %v, без себестоимости %v", before["profit"], before["profit_missing_units"])
	}
	order := call("POST", "/orders", "", obj{"customer_name": "Анна", "customer_phone": "+79001112233", "customer_email": "a@example.com",
		"delivery_address": "Екатеринбург, ул. Ленина, 1", "delivery_method": "courier", "items": []obj{{"product_id": id, "quantity": 7}}}, 201).(obj)["orders"].([]any)[0].(obj)
	// Скидка 10 % уменьшает прибыль; себестоимость берётся на момент продажи.
	if _, err := pool.Exec(context.Background(), "UPDATE orders SET payment_status = 'paid', discount_amount = 700, total_amount = 6300 WHERE id = $1", order["id"]); err != nil {
		t.Fatal(err)
	}
	call("PATCH", path, seller, obj{"cost": 1}, 200)
	after := call("GET", "/seller/analytics?days=30", seller, nil, 200).(obj)
	if diff := after["profit"].(float64) - before["profit"].(float64); math.Abs(diff-2100) > 0.01 {
		t.Fatalf("прибыль выросла на %v вместо 2100", diff)
	}

	// Товар новый, поэтому темп считается за неделю: 7 штук за 7 дней, осталось 13.
	for _, f := range call("GET", "/seller/stock-forecast", seller, nil, 200).([]any) {
		if f := f.(obj); int64(f["product_id"].(float64)) == id && (f["days_left"] != 13.0 || f["sold"] != 7.0) {
			t.Fatalf("прогноз: %v", f)
		}
	}
	reply := call("POST", "/ai/chat", seller, obj{"message": "Что скоро закончится?"}, 200).(obj)["content"].(string)
	if !strings.Contains(reply, "Чайник тестовый (хватит примерно на 13 дн.)") {
		t.Fatalf("Люся не знает прогноз: %s", reply)
	}
}

func TestSearchTyposAndRelated(t *testing.T) {
	pool, call := apiFixture(t, &config.Config{JWTSecret: "insights-fixture-secret", CORSOrigin: "*"})
	res := call("GET", "/catalog/products?q="+url.QueryEscape("науншики"), "", nil, 200).(obj)
	if res["total"].(float64) < 1 || res["corrected_query"] != "наушники" {
		t.Fatalf("поиск с опечаткой: %v, %v", res["total"], res["corrected_query"])
	}
	if res = call("GET", "/catalog/products?q="+url.QueryEscape("наушники"), "", nil, 200).(obj); res["corrected_query"] != nil {
		t.Fatalf("правильный запрос исправлен: %v", res["corrected_query"])
	}
	if res = call("GET", "/catalog/products?q="+url.QueryEscape("синхрофазотрон"), "", nil, 200).(obj); res["total"] != 0.0 {
		t.Fatalf("нашлось лишнее: %v", res["total"])
	}
	tech := scanOne[int64](t, pool, "SELECT id FROM shops WHERE name = 'Техника рядом'")
	// Гостю помощник недоступен: лимит обращений к модели общий.
	call("POST", "/catalog/assistant", "", obj{"shop_id": tech, "messages": []obj{{"role": "user", "text": "ищу наушники"}}}, 401)
	bot := call("POST", "/catalog/assistant", login(call, "home@shop.test", "seller12345"), obj{"shop_id": tech, "messages": []obj{{"role": "user", "text": "ищу науншики"}}}, 200)
	if raw, _ := json.Marshal(bot); !strings.Contains(string(raw), "Наушники") {
		t.Fatalf("помощник не понял опечатку: %s", raw)
	}

	pair := scanOne[[]int64](t, pool, `SELECT ARRAY[a.product_id, b.product_id] FROM order_items a JOIN order_items b ON a.order_id = b.order_id AND a.product_id < b.product_id
		JOIN orders o ON o.id = a.order_id AND o.payment_status = 'paid' AND o.status <> 'cancelled'
		JOIN products pa ON pa.id = a.product_id AND pa.status = 'published' JOIN products pb ON pb.id = b.product_id AND pb.status = 'published' LIMIT 1`)
	ids := func(id int64) (string, []int64) {
		r := call("GET", fmt.Sprintf("/catalog/products/%d/related", id), "", nil, 200).(obj)
		var out []int64
		for _, p := range r["items"].([]any) {
			out = append(out, int64(p.(obj)["id"].(float64)))
		}
		return r["basis"].(string), out
	}
	if basis, got := ids(pair[0]); basis != "together" || !strings.Contains(fmt.Sprint(got), fmt.Sprint(pair[1])) {
		t.Fatalf("вместе с %d: %s %v, нужен %d", pair[0], basis, got, pair[1])
	}
	// Товар без общих заказов получает популярное в магазине, но не самого себя.
	alone := scanOne[int64](t, pool, `INSERT INTO products (shop_id, name, price, stock, status) SELECT shop_id, 'Одинокий', 10, 1, 'published' FROM products WHERE id = $1 RETURNING id`, pair[0])
	if basis, got := ids(alone); basis != "popular" || len(got) == 0 || strings.Contains(fmt.Sprint(got), fmt.Sprint(alone)) {
		t.Fatalf("популярное: %s %v", basis, got)
	}
	call("GET", "/catalog/products/999999/related", "", nil, 404)
}

func TestInboxAndJournal(t *testing.T) {
	pool, call := apiFixture(t, &config.Config{JWTSecret: "insights-fixture-secret", CORSOrigin: "*"})
	pool.Exec(context.Background(), "UPDATE users SET password_hash = crypt('Admin-pass-1', gen_salt('bf', 4)) WHERE email = 'admin@shop.test'")
	admin, craft, home := login(call, "admin@shop.test", "Admin-pass-1"), login(call, "craft@shop.test", "seller12345"), login(call, "home@shop.test", "seller12345")
	homeBefore := call("GET", "/seller/notifications", home, nil, 200).(obj)["unread"].(float64)

	product := scanOne[int64](t, pool, "SELECT p.id FROM products p JOIN shops s ON s.id = p.shop_id WHERE s.name = 'Мастерская подарков' LIMIT 1")
	call("POST", fmt.Sprintf("/admin/products/%d/moderate", product), admin, obj{"decision": "rejected", "reason": "Нет описания"}, 200)
	inbox := call("GET", "/seller/notifications", craft, nil, 200).(obj)
	first := inbox["items"].([]any)[0].(obj)
	if inbox["unread"].(float64) < 1 || !strings.HasSuffix(first["title"].(string), "отклонён") || first["body"] != "Нет описания" || first["read"] != false {
		t.Fatalf("уведомление об отказе: %v", inbox)
	}
	if got := call("GET", "/seller/notifications", home, nil, 200).(obj)["unread"].(float64); got != homeBefore {
		t.Fatal("чужое уведомление попало другому продавцу")
	}
	// Чужие уведомления прочитать нельзя, свои — можно.
	call("POST", "/seller/notifications/read", home, obj{"up_to": first["id"]}, 204)
	if got := call("GET", "/seller/notifications", craft, nil, 200).(obj)["unread"].(float64); got != inbox["unread"] {
		t.Fatal("продавец отметил чужое уведомление")
	}
	call("POST", "/seller/notifications/read", craft, obj{"up_to": first["id"]}, 204)
	if got := call("GET", "/seller/notifications", craft, nil, 200).(obj)["unread"].(float64); got != 0 {
		t.Fatalf("осталось непрочитанных: %v", got)
	}

	mug := scanOne[int64](t, pool, "SELECT id FROM products WHERE name = 'Кружка керамическая'")
	pool.Exec(context.Background(), "UPDATE products SET stock = 6 WHERE id = $1", mug)
	call("POST", "/orders", "", obj{"customer_name": "Анна", "customer_phone": "+79001112233", "customer_email": "a@example.com",
		"delivery_address": "Екатеринбург, ул. Ленина, 1", "delivery_method": "courier", "items": []obj{{"product_id": mug, "quantity": 3}}}, 201)
	raw, _ := json.Marshal(call("GET", "/seller/notifications", home, nil, 200).(obj)["items"].([]any)[:2])
	if !strings.Contains(string(raw), "Новый заказ") || !strings.Contains(string(raw), "Заканчивается товар: Кружка") {
		t.Fatalf("уведомления о заказе: %s", raw)
	}

	entry := call("GET", "/admin/journal?kind=product", admin, nil, 200).([]any)[0].(obj)
	if entry["decision"] != "rejected" || entry["reason"] != "Нет описания" || entry["moderator"] == "" || entry["target_name"] == "" {
		t.Fatalf("журнал: %v", entry)
	}
	call("GET", "/admin/journal", craft, nil, 403)
}

func TestSellerChatStreamAndFallback(t *testing.T) {
	mode := "stream"
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch mode {
		case "down":
			http.Error(w, "quota", http.StatusTooManyRequests)
		case "stream", "cut":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"При\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"вет\"}}]}\n\n")
			if mode == "stream" {
				fmt.Fprint(w, "data: [DONE]\n\n")
			}
		case "plain":
			fmt.Fprint(w, `{"choices":[{"message":{"content":"Обычный ответ"}}]}`)
		}
	}))
	defer llm.Close()
	cfg := &config.Config{JWTSecret: "insights-fixture-secret", CORSOrigin: "*", LLMURL: llm.URL, LLMModel: "test"}
	pool, call := apiFixture(t, cfg)
	token := login(call, "home@shop.test", "seller12345")
	router := NewRouter(pool, cfg)
	ask := func() (parts string, last obj) {
		req := httptest.NewRequest("POST", "/api/ai/chat", strings.NewReader(`{"message":"Привет"}`))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "text/event-stream")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/event-stream") {
			t.Fatalf("%s: %d %s", mode, rec.Code, rec.Body)
		}
		for _, line := range strings.Split(rec.Body.String(), "\n") {
			if data, ok := strings.CutPrefix(line, "data: "); ok {
				last = obj{}
				if err := json.Unmarshal([]byte(data), &last); err != nil {
					t.Fatal(err)
				}
				if part, ok := last["delta"].(string); ok {
					parts += part
				}
			}
		}
		return
	}
	if parts, last := ask(); parts != "Привет" || last["content"] != "Привет" || last["provider"] != "test" || last["conversation_id"] == nil {
		t.Fatalf("поток: %q %v", parts, last)
	}
	mode = "plain"
	if parts, last := ask(); parts != "Обычный ответ" || last["content"] != parts {
		t.Fatalf("провайдер без потока: %q %v", parts, last)
	}
	// Обрыв ответа и отказ модели не оставляют продавца без ответа.
	for _, mode = range []string{"cut", "down"} {
		_, last := ask()
		if text, _ := last["content"].(string); last["provider"] != "fallback" || !strings.Contains(text, "За последние 7 дней") {
			t.Fatalf("%s: %v", mode, last)
		}
	}
	if got := call("POST", "/ai/chat", token, obj{"message": "Привет"}, 200).(obj)["provider"]; got != "fallback" {
		t.Fatalf("обычный запрос: %v", got)
	}
	if n := scanOne[int](t, pool, "SELECT count(*) FROM ai_requests WHERE status = 'error'"); n != 3 {
		t.Fatalf("сбоев в журнале: %d", n)
	}
}
