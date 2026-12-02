package payment

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebhookSignatures(t *testing.T) {
	for _, tc := range []struct {
		name, header, body, signed string
		valid                      bool
	}{
		{"raw form", "Content-HMAC", "Name=%D0%98%D0%B2%D0%B0%D0%BD+Test&Amount=123.45", "Name=%D0%98%D0%B2%D0%B0%D0%BD+Test&Amount=123.45", true},
		{"decoded form", "X-Content-HMAC", "Name=%D0%98%D0%B2%D0%B0%D0%BD+Test&Amount=123.45", "Name=Иван Test&Amount=123.45", true},
		{"tampered amount", "Content-HMAC", "Amount=1.00", "Amount=123.45", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mac := hmac.New(sha256.New, []byte("test-secret"))
			mac.Write([]byte(tc.signed))
			req := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set(tc.header, base64.StdEncoding.EncodeToString(mac.Sum(nil)))
			_, ok := NewHandler(nil, "test-terminal", "test-secret").verified(httptest.NewRecorder(), req)
			if ok != tc.valid {
				t.Fatalf("valid=%v, expected %v", ok, tc.valid)
			}
		})
	}
}
