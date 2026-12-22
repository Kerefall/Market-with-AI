package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPublicSearch(t *testing.T) {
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
	schema := fmt.Sprintf("search_fixture_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for _, name := range []string{"0001_init.up.sql", "0003_cloudpayments.sql", "0004_frontend.up.sql", "0005_delivery_method.up.sql", "0006_connected_ui.up.sql", "0007_shop_events.up.sql", "0008_checkout_requests.up.sql", "0010_product_search.up.sql", "0012_password_reset.up.sql", "0013_uploads.up.sql", "0014_store_merchandising.up.sql", "0018_moderation_and_limits.up.sql"} {
		sql, err := os.ReadFile(filepath.Join("..", "..", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("migration %s: %v", name, err)
		}
	}
	if _, err = pool.Exec(ctx, `INSERT INTO users(email,password_hash,role_id) VALUES('s@example.test','x',1);
 INSERT INTO shops(owner_id,name,status) VALUES(1,'Fixture','approved');
 INSERT INTO products(shop_id,name,description,brand,tags,sku,price,stock,status) VALUES
  (1,'Секатор профессиональный','Режет ветки до 2 см','Fiskars','сад','MP-777',1200,5,'published'),
  (1,'Перчатки садовые','Защищают руки при работе с секатором','','','MP-002',300,5,'published'),
  (1,'Лейка 5 литров','Пластиковая лейка','','полив','MP-003',450,5,'published'),
  (1,'Секатор скрытый','Не должен находиться','','','MP-004',100,5,'draft');`); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(pool)
	router := chi.NewRouter()
	router.Get("/products", h.PublicList)
	search := func(q string, extra ...string) []string {
		t.Helper()
		v := url.Values{"q": {q}}
		for i := 0; i+1 < len(extra); i += 2 {
			v.Set(extra[i], extra[i+1])
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/products?"+v.Encode(), nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("q=%q: %d %s", q, rec.Code, rec.Body)
		}
		var out struct {
			Items []struct {
				Name string `json:"name"`
			} `json:"items"`
			Total int `json:"total"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		names := make([]string, len(out.Items))
		for i, it := range out.Items {
			names[i] = it.Name
		}
		if out.Total != len(names) {
			t.Fatalf("q=%q: total %d, items %d", q, out.Total, len(names))
		}
		return names
	}
	eq := func(q string, got []string, want ...string) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("q=%q: got %v, want %v", q, got, want)
		}
	}

	// Морфология: множественное число и другой падеж; название выше упоминания в описании.
	eq("секаторы", search("секаторы"), "Секатор профессиональный", "Перчатки садовые")
	eq("садовыми перчатками", search("садовыми перчатками"), "Перчатки садовые")
	// Недонабранное слово и артикул — через подстроку, как раньше.
	eq("сека", search("сека"), "Секатор профессиональный", "Перчатки садовые")
	eq("MP-777", search("MP-777"), "Секатор профессиональный")
	// Бренд и теги участвуют в поиске.
	eq("fiskars", search("fiskars"), "Секатор профессиональный")
	eq("полив", search("полив"), "Лейка 5 литров")
	// Явная сортировка по цене важнее релевантности.
	eq("секатор price_asc", search("секатор", "sort", "price_asc"), "Перчатки садовые", "Секатор профессиональный")
	// Спецсимволы не ломают запрос.
	eq(`"%_\`, search(`"%_\`))
}
