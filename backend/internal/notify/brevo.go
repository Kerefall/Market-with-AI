package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"time"
)

// BrevoMailer отправляет письма через HTTP API Brevo (https://www.brevo.com).
// Нужен там, где исходящий SMTP закрыт, например на бесплатном тарифе Render.
type BrevoMailer struct {
	APIKey string
	From   string // "Имя <адрес>", адрес должен быть подтверждён в Brevo
	// Endpoint и Client переопределяются в тестах.
	Endpoint string
	Client   *http.Client
}

const brevoEndpoint = "https://api.brevo.com/v3/smtp/email"

type brevoAddress struct {
	Name  string `json:"name,omitempty"`
	Email string `json:"email"`
}

func (b BrevoMailer) Send(ctx context.Context, m Message) error {
	from, err := mail.ParseAddress(b.From)
	if err != nil {
		return fmt.Errorf("SMTP_FROM: %w", err)
	}
	payload, err := json.Marshal(map[string]any{
		"sender":      brevoAddress{Name: from.Name, Email: from.Address},
		"to":          []brevoAddress{{Email: m.To}},
		"subject":     oneLine(m.Subject),
		"textContent": m.Body,
	})
	if err != nil {
		return err
	}
	endpoint := b.Endpoint
	if endpoint == "" {
		endpoint = brevoEndpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("api-key", b.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	client := b.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		// Текст ошибки Brevo короткий и без секретов: попадёт в email_outbox.last_error.
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return fmt.Errorf("brevo: %s: %s", resp.Status, bytes.TrimSpace(msg))
	}
	return nil
}
