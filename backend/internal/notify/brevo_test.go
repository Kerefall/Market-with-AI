package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBrevoMailer(t *testing.T) {
	var got map[string]any
	var key string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key = r.Header.Get("api-key")
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Error(err)
		}
		if got["to"].([]any)[0].(map[string]any)["email"] == "bad@example.test" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"invalid_parameter","message":"sender not verified"}`))
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"messageId":"<1@brevo>"}`))
	}))
	defer srv.Close()

	m := BrevoMailer{APIKey: "fixture-key", From: "Market <shop@example.test>", Endpoint: srv.URL}
	if err := m.Send(context.Background(), Message{To: "buyer@example.test", Subject: "Заказ\nоформлен", Body: "Текст"}); err != nil {
		t.Fatal(err)
	}
	sender := got["sender"].(map[string]any)
	if key != "fixture-key" || sender["email"] != "shop@example.test" || sender["name"] != "Market" ||
		got["subject"] != "Заказ оформлен" || got["textContent"] != "Текст" {
		t.Fatalf("key=%q payload=%v", key, got)
	}

	err := m.Send(context.Background(), Message{To: "bad@example.test", Subject: "s", Body: "b"})
	if err == nil || !strings.Contains(err.Error(), "sender not verified") {
		t.Fatalf("ошибка Brevo должна попадать в текст ошибки: %v", err)
	}
}
