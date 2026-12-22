package ratelimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Shared — тот же token bucket, но счётчик лежит в PostgreSQL и общий для всех экземпляров API.
// Дороже обычного на один запрос к базе, поэтому нужен только там, где перебирают пароли и шлют письма.
// Если база не ответила, действует счётчик в памяти.
type Shared struct {
	*Limiter
	pool *pgxpool.Pool
	name string
}

func NewShared(pool *pgxpool.Pool, name string, limit int, per time.Duration) *Shared {
	return &Shared{Limiter: New(limit, per), pool: pool, name: name}
}

func (s *Shared) hash(key string) string {
	sum := sha256.Sum256([]byte(s.name + "\x00" + key))
	return hex.EncodeToString(sum[:])
}

const refilled = "LEAST($2::float8, l.tokens + GREATEST(0, extract(epoch FROM clock_timestamp() - l.updated_at)::float8) * $3::float8)"

// Allow тратит токен одной командой: одновременные запросы ждут друг друга на строке и не проскакивают вместе.
func (s *Shared) Allow(ctx context.Context, key string) (bool, time.Duration) {
	id := s.hash(key)
	var left float64
	err := s.pool.QueryRow(ctx, `INSERT INTO rate_limits AS l (key, tokens, updated_at)
		VALUES ($1, $2::float8 - 1, clock_timestamp())
		ON CONFLICT (key) DO UPDATE SET tokens = `+refilled+` - 1, updated_at = clock_timestamp()
		WHERE `+refilled+` >= 1 RETURNING tokens`, id, s.burst, s.perSec).Scan(&left)
	if err == nil {
		return true, 0
	}
	if errors.Is(err, pgx.ErrNoRows) {
		err = s.pool.QueryRow(ctx, "SELECT "+refilled+" FROM rate_limits l WHERE key = $1", id, s.burst, s.perSec).Scan(&left)
		if err == nil {
			return false, time.Duration(max(0, 1-left) / s.perSec * float64(time.Second))
		}
	}
	log.Printf("ratelimit: общий счётчик недоступен: %v", err)
	return s.Limiter.Allow(key)
}

// refund возвращает токен: удачный вход не расходует попытки, иначе общий демо-аккаунт или Wi-Fi быстро упрётся в лимит.
func (s *Shared) refund(ctx context.Context, key string) {
	if _, err := s.pool.Exec(ctx, "UPDATE rate_limits SET tokens = LEAST($2::float8, tokens + 1) WHERE key = $1", s.hash(key), s.burst); err != nil {
		log.Printf("ratelimit: возврат попытки: %v", err)
	}
}

// Middleware ограничивает все запросы; при onlyFailed успешные ответы попытку не тратят.
func (s *Shared) Middleware(key KeyFunc, onlyFailed bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			k := key(r)
			if k == "" {
				next.ServeHTTP(w, r)
				return
			}
			if ok, wait := s.Allow(r.Context(), k); !ok {
				reject(w, wait)
				return
			}
			if !onlyFailed {
				next.ServeHTTP(w, r)
				return
			}
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			if ww.Status() < 300 {
				s.refund(context.WithoutCancel(r.Context()), k)
			}
		})
	}
}
