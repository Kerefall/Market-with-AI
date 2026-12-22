package httpapi

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRealIP(t *testing.T) {
	_, local, _ := net.ParseCIDR("127.0.0.0/8")
	trusted := []*net.IPNet{local}

	cases := []struct {
		name, remote, realIP, xff, want string
	}{
		{"доверенный прокси, X-Real-IP", "127.0.0.1:5000", "203.0.113.7", "", "203.0.113.7"},
		{"доверенный прокси, последний из XFF", "127.0.0.1:5000", "", "1.1.1.1, 203.0.113.9", "203.0.113.9"},
		{"чужой клиент не может подменить IP", "198.51.100.1:5000", "203.0.113.7", "203.0.113.8", "198.51.100.1:5000"},
		{"мусор в заголовке игнорируется", "127.0.0.1:5000", "not-an-ip", "", "127.0.0.1:5000"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got string
			h := realIP(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.RemoteAddr }))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = c.remote
			if c.realIP != "" {
				req.Header.Set("X-Real-IP", c.realIP)
			}
			if c.xff != "" {
				req.Header.Set("X-Forwarded-For", c.xff)
			}
			h.ServeHTTP(httptest.NewRecorder(), req)
			if got != c.want {
				t.Fatalf("RemoteAddr = %q, want %q", got, c.want)
			}
		})
	}
}

func TestClientIPKeyBehindProxyWithoutIP(t *testing.T) {
	_, local, _ := net.ParseCIDR("127.0.0.0/8")
	trusted := []*net.IPNet{local}
	key := func(remote, realIPHeader string) string {
		var got string
		h := realIP(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = clientIPKey(r) }))
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = remote
		if realIPHeader != "" {
			req.Header.Set("X-Real-IP", realIPHeader)
		}
		h.ServeHTTP(httptest.NewRecorder(), req)
		return got
	}
	if k := key("127.0.0.1:5000", ""); k != "" {
		t.Fatalf("прокси не передал IP клиента — лимит по IP не применяется, got %q", k)
	}
	if k := key("127.0.0.1:5000", "203.0.113.7"); k != "203.0.113.7" {
		t.Fatalf("прокси передал IP: got %q", k)
	}
	if k := key("198.51.100.1:5000", ""); k != "198.51.100.1" {
		t.Fatalf("прямой клиент лимитируется по своему IP: got %q", k)
	}
}

func TestLoginEmailKeyKeepsBody(t *testing.T) {
	body := `{"email":"  Seller@Shop.Test ","password":"x"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	if key := bodyEmailKey("email")(req); key != "email:seller@shop.test" {
		t.Fatalf("key = %q", key)
	}
	rest, _ := io.ReadAll(req.Body)
	if string(rest) != body {
		t.Fatalf("тело запроса должно сохраниться для обработчика, got %q", rest)
	}

	bad := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("not json"))
	if key := bodyEmailKey("email")(bad); key != "" {
		t.Fatalf("для невалидного JSON ключ должен быть пустым, got %q", key)
	}
}
