// Package ratelimit — ограничение частоты запросов алгоритмом token bucket, в памяти процесса.
// Счётчики не общие между экземплярами API: при нескольких репликах лимит действует на каждую отдельно.
package ratelimit

import (
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"shopai/internal/httpx"
)

type bucket struct {
	tokens float64
	last   time.Time
}

type Limiter struct {
	mu        sync.Mutex
	burst     float64
	perSec    float64
	buckets   map[string]*bucket
	lastSweep time.Time
	now       func() time.Time
}

// New разрешает limit запросов за период per; запас (burst) равен limit.
func New(limit int, per time.Duration) *Limiter {
	return &Limiter{
		burst:   float64(limit),
		perSec:  float64(limit) / per.Seconds(),
		buckets: map[string]*bucket{},
		now:     time.Now,
	}
}

// Allow тратит один токен для key. Если токенов нет, возвращает false и время до следующего.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)

	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	} else {
		b.tokens = math.Min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.perSec)
		b.last = now
	}
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / l.perSec * float64(time.Second))
	return false, wait
}

// sweep раз в минуту удаляет полностью восстановившиеся корзины, чтобы map не рос бесконечно.
func (l *Limiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < time.Minute {
		return
	}
	l.lastSweep = now
	full := time.Duration(l.burst / l.perSec * float64(time.Second))
	for k, b := range l.buckets {
		if now.Sub(b.last) >= full {
			delete(l.buckets, k)
		}
	}
}

// KeyFunc выбирает ключ лимита для запроса. Пустая строка — запрос не ограничивается.
type KeyFunc func(*http.Request) string

// ByIP — ключ по адресу клиента (r.RemoteAddr после middleware определения реального IP).
func ByIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// Middleware отвечает 429 с заголовком Retry-After, когда лимит для ключа исчерпан.
func (l *Limiter) Middleware(key KeyFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			k := key(r)
			if k == "" {
				next.ServeHTTP(w, r)
				return
			}
			if ok, wait := l.Allow(k); !ok {
				reject(w, wait)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func reject(w http.ResponseWriter, wait time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
	httpx.Error(w, http.StatusTooManyRequests, "too many requests")
}
