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
