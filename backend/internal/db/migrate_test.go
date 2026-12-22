package db

import (
	"context"
	"os"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"shopai/migrations"
)

func TestLoadMigrationsFromRepo(t *testing.T) {
	migs, err := LoadMigrations(migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if len(migs) == 0 {
		t.Fatal("нет миграций")
	}
	for i, m := range migs {
		if i > 0 && m.Version <= migs[i-1].Version {
			t.Fatalf("порядок нарушен: %s после %s", m.Name, migs[i-1].Name)
		}
		if _, ok := legacyProbes[m.Version]; !ok && m.Version <= 8 {
			t.Fatalf("для старой миграции %s нет проверки baseline", m.Name)
		}
	}
}

func TestLoadMigrationsRejects(t *testing.T) {
	cases := map[string]fstest.MapFS{
		"без номера":    {"init.sql": {Data: []byte("SELECT 1;")}},
		"повтор номера": {"0001_a.sql": {Data: []byte("SELECT 1;")}, "0001_b.up.sql": {Data: []byte("SELECT 1;")}},
		"свой BEGIN":    {"0001_a.sql": {Data: []byte("BEGIN;\nSELECT 1;\nCOMMIT;")}},
	}
	for name, fsys := range cases {
		if _, err := LoadMigrations(fsys); err == nil {
			t.Errorf("%s: ожидалась ошибка", name)
		}
	}
	ok := fstest.MapFS{"0001_a.up.sql": {Data: []byte("SELECT 1;")}, "0001_a.down.sql": {Data: []byte("SELECT 2;")}}
	migs, err := LoadMigrations(ok)
	if err != nil || len(migs) != 1 {
		t.Fatalf(".down.sql должен пропускаться: %v %v", migs, err)
	}
}

// Интеграционный тест на настоящем PostgreSQL. База должна быть пустой: тест её очищает.
//
//	MIGRATE_TEST_DATABASE_URL=postgres://shop:shop@localhost:5433/migtest?sslmode=disable go test ./internal/db
func TestMigrateIntegration(t *testing.T) {
	url := os.Getenv("MIGRATE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("MIGRATE_TEST_DATABASE_URL не задан")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	reset := func() {
		if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
			t.Fatal(err)
		}
	}
	all, err := LoadMigrations(migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	countApplied := func() int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("пустая база", func(t *testing.T) {
		reset()
		if err := Migrate(ctx, pool, migrations.FS); err != nil {
			t.Fatal(err)
		}
		if n := countApplied(); n != len(all) {
			t.Fatalf("применено %d из %d", n, len(all))
		}
		if err := Migrate(ctx, pool, migrations.FS); err != nil {
			t.Fatalf("повторный запуск должен ничего не делать: %v", err)
		}
	})

	t.Run("старая база от initdb до 0005", func(t *testing.T) {
		reset()
		// Так базу создавал docker-entrypoint-initdb.d: SQL выполнен, версии нигде не записаны.
		for _, m := range all {
			if m.Version > 5 {
				break
			}
			if _, err := pool.Exec(ctx, m.SQL); err != nil {
				t.Fatalf("%s: %v", m.Name, err)
			}
		}
		if err := Migrate(ctx, pool, migrations.FS); err != nil {
			t.Fatal(err)
		}
		if n := countApplied(); n != len(all) {
			t.Fatalf("применено %d из %d", n, len(all))
		}
		var admins int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE email='admin@shop.test'`).Scan(&admins); err != nil {
			t.Fatal(err)
		}
		if admins != 1 {
			t.Fatalf("демо-данные не должны накатиться повторно: admin x%d", admins)
		}
	})

	t.Run("ошибка в миграции откатывается целиком", func(t *testing.T) {
		reset()
		bad := fstest.MapFS{
			"0001_ok.sql":  {Data: []byte("CREATE TABLE t1 (id int);")},
			"0002_bad.sql": {Data: []byte("CREATE TABLE t2 (id int);\nSELECT * FROM no_such_table;")},
		}
		if err := Migrate(ctx, pool, bad); err == nil {
			t.Fatal("ожидалась ошибка")
		}
		var t2 bool
		if err := pool.QueryRow(ctx, `SELECT to_regclass('public.t2') IS NOT NULL`).Scan(&t2); err != nil {
			t.Fatal(err)
		}
		if t2 {
			t.Fatal("частично выполненная миграция не должна оставлять следов")
		}
		if n := countApplied(); n != 1 {
			t.Fatalf("должна быть записана только 0001, записано %d", n)
		}
	})
}

// Демо-данные нужны для показа: проверяем, что они полные и непротиворечивые.
func TestDemoData(t *testing.T) {
	url := os.Getenv("MIGRATE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("MIGRATE_TEST_DATABASE_URL не задан")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	checks := map[string]struct {
		sql  string
		want int
	}{
		"вход под каждой ролью": {`SELECT count(DISTINCT r.name) FROM (VALUES ('admin@shop.test','admin12345'),('garden@shop.test','seller12345'),('buyer@shop.test','buyer12345')) v(email,pass)
			JOIN users u ON u.email=v.email AND u.password_hash=crypt(v.pass,u.password_hash) JOIN roles r ON r.id=u.role_id`, 3},
		"магазины на витрине":      {`SELECT count(*) FROM shops WHERE status='approved'`, 3},
		"магазины на модерации":    {`SELECT count(*) FROM shops WHERE status='pending'`, 1},
		"все новые заказы":         {`SELECT count(*) FROM orders WHERE number LIKE 'ORD-DEMO-01%' AND total_amount>0`, 15},
		"товары без фото":          {`SELECT count(*) FROM products p WHERE NOT EXISTS(SELECT 1 FROM product_images i WHERE i.product_id=p.id AND i.url LIKE '/images/%')`, 0},
		"суммы не сходятся":        {`SELECT count(*) FROM orders o WHERE total_amount+discount_amount<>(SELECT sum(quantity*unit_price) FROM order_items i WHERE i.order_id=o.id)`, 0},
		"оплата не сходится":       {`SELECT count(*) FROM orders o WHERE payment_status='paid' AND total_amount IS DISTINCT FROM (SELECT sum(amount) FROM payments p WHERE p.order_id=o.id)`, 0},
		"история не сходится":      {`SELECT count(*) FROM orders o WHERE status<>(SELECT h.status FROM order_status_history h WHERE h.order_id=o.id ORDER BY changed_at DESC,id DESC LIMIT 1)`, 0},
		"действующие промокоды":    {`SELECT count(*) FROM promotions WHERE active AND ends_at>now()`, 3},
		"товары со скидкой":        {`SELECT count(*) FROM products WHERE effective_product_price(id,price,now())<price`, 4},
		"отзывы на модерации":      {`SELECT count(*) FROM reviews WHERE status='pending'`, 1},
		"опубликованные отзывы":    {`SELECT count(*) FROM reviews WHERE status='published'`, 9},
		"товары в подборках":       {`SELECT count(*) FROM shop_collection_items`, 8},
		"статусы заказов в показе": {`SELECT count(DISTINCT status) FROM orders`, 5},
	}
	for name, c := range checks {
		var got int
		if err := pool.QueryRow(ctx, c.sql).Scan(&got); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got != c.want {
			t.Errorf("%s: %d, ожидалось %d", name, got, c.want)
		}
	}
}
