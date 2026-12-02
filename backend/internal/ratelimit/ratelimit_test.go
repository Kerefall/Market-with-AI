package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func fakeClock(l *Limiter) *time.Time {
	t := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return t }
	return &t
}

func TestAllowBurstThenRefill(t *testing.T) {
	l := New(3, time.Minute) // 1 токен в 20 секунд
	now := fakeClock(l)

	for i := 0; i < 3; i++ {
		if ok, _ := l.Allow("a"); !ok {
			t.Fatalf("запрос %d должен пройти", i+1)
		}
	}
	ok, wait := l.Allow("a")
	if ok {
		t.Fatal("4-й запрос должен быть отклонён")
	}
	if wait <= 0 || wait > 20*time.Second {
		t.Fatalf("неверное время ожидания: %v", wait)
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("у другого ключа свой лимит")
	}

	*now = now.Add(20 * time.Second)
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("через 20 секунд должен восстановиться 1 токен")
	}
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("восстановился только 1 токен")
	}
}

func TestSweepRemovesFullBuckets(t *testing.T) {
	l := New(2, time.Minute)
	now := fakeClock(l)
	l.Allow("a")
	*now = now.Add(2 * time.Minute)
	l.Allow("b")
	if _, ok := l.buckets["a"]; ok {
		t.Fatal("восстановившаяся корзина должна удаляться")
	}
}

func TestMiddleware(t *testing.T) {
	l := New(1, time.Minute)
	fakeClock(l)
	h := l.Middleware(ByIP)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	do := func(addr string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := do("1.2.3.4:1000"); rec.Code != http.StatusNoContent {
		t.Fatalf("первый запрос: %d", rec.Code)
	}
	rec := do("1.2.3.4:2000") // другой порт, тот же IP
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("второй запрос: %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") != "60" {
		t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	if rec := do("5.6.7.8:1000"); rec.Code != http.StatusNoContent {
		t.Fatalf("другой IP: %d", rec.Code)
	}
}

func TestMiddlewareEmptyKeySkips(t *testing.T) {
	l := New(1, time.Minute)
	h := l.Middleware(func(*http.Request) string { return "" })(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("запрос без ключа не должен ограничиваться: %d", rec.Code)
		}
	}
}
