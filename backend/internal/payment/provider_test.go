package payment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLookup(t *testing.T) {
	for _, id := range []int64{0, 123} {
		t.Run(map[bool]string{true: "by transaction", false: "by invoice"}[id > 0], func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				user, password, ok := r.BasicAuth()
				if !ok || user != "fixture-terminal" || password != "fixture-secret" {
					t.Error("missing provider authentication")
				}
				if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
					t.Error("invalid provider request")
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					http.Error(w, "invalid request", 400)
					return
				}
				if id > 0 {
					if r.URL.Path != "/payments/get" || body["TransactionId"] != float64(id) {
						t.Errorf("unexpected transaction lookup: %s %v", r.URL.Path, body)
					}
				} else if r.URL.Path != "/payments/find" || body["InvoiceId"] != "ORD-fixture" {
					t.Errorf("unexpected invoice lookup: %s %v", r.URL.Path, body)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"Success":true,"Model":{"TransactionId":123,"PublicId":"fixture-terminal","InvoiceId":"ORD-fixture","Amount":123.45,"Currency":"RUB","Status":"Completed","Type":0,"Refunded":false}}`))
			}))
			defer server.Close()
			h := NewHandler(nil, "fixture-terminal", "fixture-secret")
			h.apiURL = server.URL
			got, err := h.lookup(context.Background(), "ORD-fixture", id)
			if err != nil || got == nil || !got.matches("ORD-fixture", "fixture-terminal", 123.45) {
				t.Fatalf("unexpected provider result: %v %v", got, err)
			}
		})
	}
}

func TestLookupFailure(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		wantErr    bool
	}{
		{"not found", `{"Success":false,"Message":"Not found"}`, 200, false},
		{"no model", `{"Success":true}`, 200, false},
		{"invalid credentials", `{}`, 401, true},
		{"unavailable", `{}`, 503, true},
		{"invalid response", `not json`, 200, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			h := NewHandler(nil, "fixture-terminal", "fixture-secret")
			h.apiURL = server.URL
			got, err := h.lookup(context.Background(), "ORD-fixture", 0)
			if got != nil || errors.Is(err, errProvider) != tc.wantErr {
				t.Fatalf("unexpected result: %v %v", got, err)
			}
		})
	}
}

func TestTransactionMustMatchOrder(t *testing.T) {
	original := transaction{ID: 123, PublicID: "fixture-terminal", InvoiceID: "ORD-fixture", Amount: 123.45, Currency: "RUB", Status: "Completed"}
	if !original.matches("ORD-fixture", "fixture-terminal", 123.45) {
		t.Fatal("matching payment rejected")
	}
	for _, tc := range []struct {
		name   string
		change func(*transaction)
	}{
		{"another terminal", func(v *transaction) { v.PublicID = "other" }},
		{"another invoice", func(v *transaction) { v.InvoiceID = "ORD-other" }},
		{"another amount", func(v *transaction) { v.Amount = 123.46 }},
		{"another currency", func(v *transaction) { v.Currency = "USD" }},
		{"refund operation", func(v *transaction) { v.Type = 2 }},
		{"refunded", func(v *transaction) { v.Refunded = true }},
		{"no transaction", func(v *transaction) { v.ID = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := original
			tc.change(&v)
			if v.matches("ORD-fixture", "fixture-terminal", 123.45) {
				t.Fatal("unrelated payment accepted")
			}
		})
	}
}

func TestConfigurationRequiresBothKeys(t *testing.T) {
	for _, keys := range [][2]string{{"", ""}, {"fixture-terminal", ""}, {"", "fixture-secret"}, {"fixture-terminal", "fixture-secret"}} {
		h := NewHandler(nil, keys[0], keys[1])
		w := httptest.NewRecorder()
		h.Config(w, httptest.NewRequest("GET", "/", nil))
		var got struct {
			Provider string `json:"provider"`
			Enabled  bool   `json:"enabled"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.Provider != "cloudpayments" || got.Enabled != (keys[0] != "" && keys[1] != "") || strings.Contains(w.Body.String(), "fixture-") {
			t.Fatalf("invalid public config: %s", w.Body.String())
		}
		if got.Enabled {
			continue
		}
		for _, handler := range []http.HandlerFunc{h.Intent, h.Verify} {
			w = httptest.NewRecorder()
			handler(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"email":"fixture@example.test"}`)))
			if w.Code != 503 {
				t.Fatalf("unconfigured payment allowed: %d", w.Code)
			}
		}
	}
}
