// Package jobs — разовый проход фоновых задач по HTTP-запросу.
// Нужен хостингам вроде Vercel: там процесс работает только во время запросов и бесконечные циклы не выполняются.
package jobs

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"shopai/internal/cleanup"
	"shopai/internal/httpx"
	"shopai/internal/notify"
	"shopai/internal/order"
	"shopai/internal/payment"
)

// maxRun ограничивает один проход: недоделанное останется в очередях до следующего вызова.
const maxRun = 50 * time.Second

type Runner struct {
	Pool    *pgxpool.Pool
	Mailer  notify.Mailer
	Refunds *payment.Handler
	// OrderTimeout — срок оплаты заказа; 0 отключает автоотмену.
	OrderTimeout  time.Duration
	RetentionDays int
}

// Run выполняет один проход. Очереди берут записи через FOR UPDATE SKIP LOCKED, поэтому одновременные вызовы безопасны.
// Ошибка одной задачи не мешает остальным; возвращается false, если хотя бы одна не удалась.
func (j Runner) Run(ctx context.Context, withCleanup bool) bool {
	ok := true
	check := func(name string, err error) {
		if err != nil {
			ok = false
			log.Printf("jobs: %s: %v", name, err)
		}
	}
	if j.OrderTimeout > 0 {
		_, err := order.ExpireUnpaid(ctx, j.Pool, j.OrderTimeout)
		check("автоотмена заказов", err)
	}
	for ctx.Err() == nil {
		processed, err := j.Refunds.ProcessRefund(ctx)
		check("возвраты", err)
		if err != nil || !processed {
			break
		}
	}
	if withCleanup {
		_, err := cleanup.Run(ctx, j.Pool, j.RetentionDays)
		check("очистка", err)
	}
	// Письма последними: предыдущие задачи могли поставить в очередь новые.
	_, err := notify.SendPending(ctx, j.Pool, j.Mailer)
	check("письма", err)
	return ok
}

// Handler запускает проход по запросу с заголовком Authorization: Bearer <secret>.
// GET (ежедневный cron Vercel) дополнительно удаляет устаревшие записи, POST отправляет фронтенд после действий на сайте.
func (j Runner) Handler(secret string) http.HandlerFunc {
	want := sha256.Sum256([]byte("Bearer " + secret))
	return func(w http.ResponseWriter, r *http.Request) {
		got := sha256.Sum256([]byte(r.Header.Get("Authorization")))
		if secret == "" || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), maxRun)
		defer cancel()
		if !j.Run(ctx, r.Method == http.MethodGet) {
			httpx.Error(w, http.StatusInternalServerError, "jobs failed")
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}
