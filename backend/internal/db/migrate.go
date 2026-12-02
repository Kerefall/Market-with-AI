package db

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// migrationLockID — ключ advisory-lock, чтобы два экземпляра API не накатывали миграции одновременно.
const migrationLockID = 727_100_001

type migration struct {
	Version int64
	Name    string
	SQL     string
}

var (
	versionRe = regexp.MustCompile(`^(\d+)_`)
	// Каждая миграция выполняется в транзакции мигратора, поэтому свои BEGIN/COMMIT в файле запрещены.
	ownTxRe = regexp.MustCompile(`(?im)^\s*(BEGIN|COMMIT|ROLLBACK)\s*;`)
)

// LoadMigrations читает *.sql из fsys (кроме *.down.sql) и сортирует по номеру версии.
func LoadMigrations(fsys fs.FS) ([]migration, error) {
	names, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return nil, err
	}
	seen := map[int64]string{}
	var out []migration
	for _, name := range names {
		if strings.HasSuffix(name, ".down.sql") {
			continue
		}
		m := versionRe.FindStringSubmatch(name)
		if m == nil {
			return nil, fmt.Errorf("migration %q: имя должно начинаться с номера, например 0009_name.up.sql", name)
		}
		v, _ := strconv.ParseInt(m[1], 10, 64)
		if prev, dup := seen[v]; dup {
			return nil, fmt.Errorf("migrations %q и %q имеют одинаковый номер %d", prev, name, v)
		}
		seen[v] = name
		body, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		if ownTxRe.Match(body) {
			return nil, fmt.Errorf("migration %q: уберите BEGIN/COMMIT, мигратор сам оборачивает файл в транзакцию", name)
		}
		out = append(out, migration{Version: v, Name: name, SQL: string(body)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

// legacyProbes определяют, какие миграции уже есть в базе, созданной до появления мигратора
// (тогда SQL выполнял docker-entrypoint-initdb.d и нигде не записывал версии).
// Для новых миграций проверки не нужны: они попадут в schema_migrations обычным путём.
var legacyProbes = map[int64]string{
	1: `to_regclass('public.users') IS NOT NULL`,
	2: `to_regclass('public.users') IS NOT NULL`, // демо-данные initdb всегда накатывал вместе с 0001
	3: `EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name='payments' AND column_name='provider')`,
	4: `EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name='shops' AND column_name='phone')`,
	5: `EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name='orders' AND column_name='delivery_method')`,
	6: `EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name='users' AND column_name='is_blocked')`,
	7: `to_regclass('public.shop_events') IS NOT NULL`,
	8: `to_regclass('public.checkout_requests') IS NOT NULL`,
}

// Migrate применяет ещё не применённые миграции, каждую в отдельной транзакции.
func Migrate(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) error {
	migs, err := LoadMigrations(fsys)
	if err != nil {
		return err
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockID); err != nil {
		return fmt.Errorf("lock: %w", err)
	}
	defer func() { _, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrationLockID) }()

	var tableExisted, legacySchema bool
	if err := conn.QueryRow(ctx, `SELECT to_regclass('public.schema_migrations') IS NOT NULL, to_regclass('public.users') IS NOT NULL`).
		Scan(&tableExisted, &legacySchema); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    BIGINT PRIMARY KEY,
		name       TEXT NOT NULL,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	if !tableExisted && legacySchema {
		for _, m := range migs {
			probe, ok := legacyProbes[m.Version]
			if !ok {
				continue
			}
			var present bool
			if err := conn.QueryRow(ctx, `SELECT `+probe).Scan(&present); err != nil {
				return fmt.Errorf("baseline %s: %w", m.Name, err)
			}
			if present {
				if _, err := conn.Exec(ctx, `INSERT INTO schema_migrations (version, name) VALUES ($1, $2) ON CONFLICT DO NOTHING`, m.Version, m.Name); err != nil {
					return err
				}
				log.Printf("migrate: %s уже есть в базе, отмечена как применённая", m.Name)
			}
		}
	}

	applied := map[int64]bool{}
	rows, err := conn.Query(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		applied[v] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	count := 0
	for _, m := range migs {
		if applied[m.Version] {
			continue
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			return err
		}
		// Без аргументов pgx использует simple protocol, поэтому несколько команд в файле допустимы.
		if _, err := tx.Exec(ctx, m.SQL); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("migration %s: %w", m.Name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version, name) VALUES ($1, $2)`, m.Version, m.Name); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("record %s: %w", m.Name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit %s: %w", m.Name, err)
		}
		log.Printf("migrate: применена %s", m.Name)
		count++
	}
	if count == 0 {
		log.Println("migrate: схема актуальна")
	}
	return nil
}
