package httpapi

import (
	"net/http/httptest"
	"shopai/internal/config"
	"strings"
	"testing"
)

func TestNoSimulatedPaymentRoute(t *testing.T) {
	for _, configured := range []bool{false, true} {
		cfg := &config.Config{JWTSecret: "fixture-jwt-secret"}
		if configured {
			cfg.CPPublicID = "fixture-terminal"
			cfg.CPAPISecret = "fixture-secret"
		}
		router := NewRouter(nil, cfg)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("POST", "/api/orders/ORD-fixture/pay", strings.NewReader(`{"email":"fixture@example.test","simulate":"success"}`)))
		if w.Code != 404 {
			t.Fatalf("simulated payment endpoint remains available: %d", w.Code)
		}
	}
}

func TestPublicDemoRouteIsIsolated(t *testing.T) {
	for _, tc := range []struct {
		enabled, keys bool
		want          int
	}{{false, false, 404}, {true, false, 400}, {true, true, 404}} {
		cfg := &config.Config{JWTSecret: "fixture-jwt-secret", CPPublicDemo: tc.enabled}
		if tc.keys {
			cfg.CPPublicID = "fixture-terminal"
			cfg.CPAPISecret = "fixture-secret"
		}
		w := httptest.NewRecorder()
		NewRouter(nil, cfg).ServeHTTP(w, httptest.NewRequest("POST", "/api/orders/ORD-fixture/payment/demo-complete", strings.NewReader(`{"transaction_id":"bad"}`)))
		if w.Code != tc.want {
			t.Fatalf("demo enabled=%v own keys=%v: %d, want %d", tc.enabled, tc.keys, w.Code, tc.want)
		}
	}
}
