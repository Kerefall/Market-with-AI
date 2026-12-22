package httpapi

import (
	"context"
	"crypto/subtle"
	"net"
	"net/http"
	"strings"

	"shopai/internal/ratelimit"
)

type proxiedKey struct{}
type verifiedKey struct{}

// Заголовки, в которых сайт передаёт адрес посетителя. Вторым идёт общий секрет:
// без него адрес мог бы подставить кто угодно.
const (
	clientIPHeader     = "X-Client-IP"
	clientSecretHeader = "X-Client-IP-Secret"
)

// verifiedIP берёт адрес посетителя там, где подделать его нельзя: от сайта с общим секретом
// или, на Vercel, из X-Real-IP, который платформа всегда переписывает сама.
func verifiedIP(secret string, onVercel bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := ""
			if secret != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get(clientSecretHeader)), []byte(secret)) == 1 {
				ip = r.Header.Get(clientIPHeader)
			} else if onVercel {
				ip = r.Header.Get("X-Real-IP")
			}
			r.Header.Del(clientSecretHeader)
			if net.ParseIP(ip) != nil {
				r.RemoteAddr = ip
				r = r.WithContext(context.WithValue(r.Context(), verifiedKey{}, true))
			}
			next.ServeHTTP(w, r)
		})
	}
}

func hasVerifiedIP(r *http.Request) bool {
	ok, _ := r.Context().Value(verifiedKey{}).(bool)
	return ok
}

// realIP подменяет r.RemoteAddr адресом клиента из X-Real-IP / X-Forwarded-For,
// но только если запрос пришёл от доверенного прокси (фронтенд Next.js, nginx).
// Иначе любой клиент мог бы подставить чужой IP и обойти лимиты.
// Если доверенный прокси адрес клиента не передал, запрос помечается: его IP — это адрес
// самого прокси, общий для всех посетителей, и лимитировать по нему нельзя.
func realIP(trusted []*net.IPNet) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if hasVerifiedIP(r) {
				next.ServeHTTP(w, r)
				return
			}
			if peer := remoteIP(r.RemoteAddr); peer != nil && ipIn(peer, trusted) {
				if ip := forwardedIP(r); ip != "" {
					r.RemoteAddr = ip
				} else {
					r = r.WithContext(context.WithValue(r.Context(), proxiedKey{}, true))
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// clientIPKey — ключ лимита по IP клиента. Пустая строка (без лимита), если IP клиента неизвестен:
// иначе все посетители за прокси делили бы один общий лимит.
func clientIPKey(r *http.Request) string {
	if unknown, _ := r.Context().Value(proxiedKey{}).(bool); unknown {
		return ""
	}
	key := ratelimit.ByIP(r)
	// Одному абоненту IPv6 выдают целую сеть /64: считаем её одним адресом.
	if ip := net.ParseIP(key); ip != nil && ip.To4() == nil {
		return ip.Mask(net.CIDRMask(64, 128)).String() + "/64"
	}
	return key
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
