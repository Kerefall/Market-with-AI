package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"shopai/internal/auth"
	"shopai/internal/httpx"
	"shopai/internal/shop"
	"strings"
	"time"
)

func (c *httpClient) CompleteImage(ctx context.Context, data string) (string, error) {
	body, _ := json.Marshal(map[string]any{"model": c.model, "messages": []any{map[string]any{"role": "system", "content": "Опиши товар по фото. Не выдумывай невидимые свойства, состав, бренд и цену. Верни только JSON: {\"name\":\"\",\"description\":\"\",\"attributes\":[{\"name\":\"\",\"value\":\"\"}]}"}, map[string]any{"role": "user", "content": []any{map[string]string{"type": "text", "text": "Краткая карточка товара на русском языке"}, map[string]any{"type": "image_url", "image_url": map[string]string{"url": data}}}}}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if resp.StatusCode != 200 {
		return "", httpxProviderError{}
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
	if err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", httpxProviderError{}
	}
	return out.Choices[0].Message.Content, nil
}

type httpxProviderError struct{}

func (httpxProviderError) Error() string { return "AI provider error" }
func (h *Handler) Photo(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	status := "error"
	defer func() { h.logRequest(r.Context(), auth.FromContext(r.Context()).UserID, nil, "photo", status, started) }()
	if _, ok := shop.SellerShopID(w, r, h.pool); !ok {
		return
	}
	client, ok := h.llm.(interface {
		CompleteImage(context.Context, string) (string, error)
	})
	if !ok {
		httpx.Error(w, 503, "image generation is not configured")
		return
	}
	var in struct {
		Image string `json:"image"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		httpx.Error(w, 400, "invalid image")
		return
	}
	parts := strings.SplitN(in.Image, ",", 2)
	if len(parts) != 2 || len(in.Image) > 12<<20 || (parts[0] != "data:image/png;base64" && parts[0] != "data:image/jpeg;base64") {
		httpx.Error(w, 400, "unsupported image type")
		return
	}
	raw, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil || len(raw) > 8<<20 {
		httpx.Error(w, 400, "invalid image")
		return
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 40000000 {
		httpx.Error(w, 400, "invalid image")
		return
	}
	text, err := client.CompleteImage(r.Context(), in.Image)
	if err != nil {
		httpx.Error(w, 502, "AI provider error")
		return
	}
	var result struct {
		Name        string      `json:"name"`
		Description string      `json:"description"`
		Attributes  []Attribute `json:"attributes"`
	}
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimSuffix(text, "```")
	if json.Unmarshal([]byte(text), &result) != nil || strings.TrimSpace(result.Name) == "" || len([]rune(result.Name)) > 200 || len(result.Description) > 12000 || len(result.Attributes) > 30 {
		httpx.Error(w, 502, "AI provider error")
		return
	}
	status = "success"
	httpx.JSON(w, 200, result)
}
