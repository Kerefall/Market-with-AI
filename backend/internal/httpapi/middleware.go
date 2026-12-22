package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

// securityHeaders запрещает показывать ответы API во фреймах, угадывать тип файла и выполнять что-либо из них.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// accessLog пишет запросы без строки параметров: в ней бывают email покупателей.
func accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		defer func() {
			log.Printf("[%s] %s %q %d %dB %s", middleware.GetReqID(r.Context()), r.Method, r.URL.Path,
				ww.Status(), ww.BytesWritten(), time.Since(started).Round(time.Millisecond))
		}()
		next.ServeHTTP(ww, r)
	})
}

// bodyEmailKey — ключ лимита по адресу из JSON-поля запроса: защищает аккаунт от подбора пароля,
// а чужой ящик от потока писем, даже при смене IP. Тело восстанавливается для обработчика.
func bodyEmailKey(field string) func(*http.Request) string {
	return func(r *http.Request) string {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		_ = r.Body.Close()
		r.Body = io.NopCloser(bytes.NewReader(body))
		if err != nil {
			return ""
		}
		// Разбираем так же, как обработчик (httpx.Decode): имя поля без учёта регистра, действует последнее.
		// Тело, которое не разбирается целиком, обработчик отклонит сам.
		email := ""
		dec := json.NewDecoder(bytes.NewReader(body))
		if t, err := dec.Token(); err != nil || t != json.Delim('{') {
			return ""
		}
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return ""
			}
			var value json.RawMessage
			if err = dec.Decode(&value); err != nil {
				return ""
			}
			if name, _ := key.(string); strings.EqualFold(name, field) {
				var s *string
				if json.Unmarshal(value, &s) == nil && s != nil {
					email = strings.ToLower(strings.TrimSpace(*s))
				}
			}
		}
		if email == "" {
			return ""
		}
		return "email:" + email
	}
}
