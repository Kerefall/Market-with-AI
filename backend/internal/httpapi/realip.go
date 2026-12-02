package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
)

// realIP подменяет r.RemoteAddr адресом клиента из X-Real-IP / X-Forwarded-For,
// но только если запрос пришёл от доверенного прокси (фронтенд Next.js, nginx).
// Иначе любой клиент мог бы подставить чужой IP и обойти лимиты.
func realIP(trusted []*net.IPNet) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if peer := remoteIP(r.RemoteAddr); peer != nil && ipIn(peer, trusted) {
				if ip := forwardedIP(r); ip != "" {
					r.RemoteAddr = ip
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func forwardedIP(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(v) != nil {
		return v
	}
	// Берём последний адрес: его дописал ближайший к нам прокси, первые клиент может подделать.
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if v := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(v) != nil {
			return v
		}
	}
	return ""
}

func remoteIP(addr string) net.IP {
	if host, _, err := net.SplitHostPort(addr); err == nil {
		addr = host
	}
	return net.ParseIP(addr)
}

func ipIn(ip net.IP, nets []*net.IPNet) bool {
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// loginEmailKey — ключ лимита по email из тела запроса на вход: защищает конкретный аккаунт
// от подбора пароля даже при смене IP. Тело восстанавливается для обработчика.
func loginEmailKey(r *http.Request) string {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	_ = r.Body.Close()
	r.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil {
		return ""
	}
	var req struct {
		Email string `json:"email"`
	}
	if json.Unmarshal(body, &req) != nil {
		return ""
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" {
		return ""
	}
	return "email:" + email
}
