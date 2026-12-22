// Package cleanup — периодическое удаление служебных записей, которые больше не нужны.
package cleanup

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"shopai/internal/notify"
)

// Run удаляет устаревшие записи и возвращает число удалённых по каждой задаче.
func Run(ctx context.Context, pool *pgxpool.Pool, retentionDays int) (map[string]int64, error) {
	tasks := []struct {
		name, sql string
		args      []any
	}{
		// Ссылки сброса пароля живут час; просроченные бесполезны.
		{"ссылки сброса пароля", "DELETE FROM password_reset_tokens WHERE expires_at < now()", nil},
		// Отправленные письма и письма, исчерпавшие попытки, храним срок для разбора проблем.
		// Письма, которые ещё будут отправляться, не трогаем.
		{"письма", `DELETE FROM email_outbox WHERE COALESCE(sent_at, created_at) < now() - make_interval(days => $1)
			AND (sent_at IS NOT NULL OR attempts >= $2)`, []any{retentionDays, notify.MaxAttempts}},
		// Защита от двойного оформления нужна на минуты, пока клиент может повторить запрос.
		{"счётчики попыток", "DELETE FROM rate_limits WHERE updated_at < now() - interval '1 day'", nil},
		{"прочитанные уведомления", "DELETE FROM notifications WHERE read_at < now() - make_interval(days => $1)", []any{retentionDays}},
		{"ключи повторного оформления", "DELETE FROM checkout_requests WHERE created_at < now() - make_interval(days => $1)", []any{retentionDays}},
	}
	deleted := map[string]int64{}
	for _, t := range tasks {
		tag, err := pool.Exec(ctx, t.sql, t.args...)
		if err != nil {
			return deleted, err
		}
		deleted[t.name] = tag.RowsAffected()
	}
	return deleted, nil
}

// Loop запускает очистку сразу и затем раз в every, пока не отменён ctx.
func Loop(ctx context.Context, pool *pgxpool.Pool, retentionDays int, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		deleted, err := Run(ctx, pool, retentionDays)
		if err != nil && ctx.Err() == nil {
			log.Printf("cleanup: %v", err)
		}
		for name, n := range deleted {
			if n > 0 {
				log.Printf("cleanup: удалено %s: %d", name, n)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
