package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"shopai/internal/auth"
	"shopai/internal/httpx"
	"shopai/internal/shop"
)

const (
	maxCardTips       = 5
	maxCardAttributes = 8
	maxCardKeywords   = 8
)

type cardInput struct {
	Name        string      `json:"name"`
	CategoryID  *int64      `json:"category_id"`
	Brand       string      `json:"brand"`
	Description string      `json:"description"`
	Attributes  []Attribute `json:"attributes"`
	Keywords    []string    `json:"keywords"`
	Photos      int         `json:"photos"`
	Price       float64     `json:"price"`
}

type cardAdvice struct {
	Tips       []string    `json:"tips"`
	Category   string      `json:"category"`
	Attributes []Attribute `json:"attributes"`
	Keywords   []string    `json:"keywords"`
}

// Card: POST /api/ai/card. Люся разбирает карточку: что исправить, какие характеристики и ключевые слова добавить.
// Ничего не сохраняет: предложения применяет сам продавец.
func (h *Handler) Card(w http.ResponseWriter, r *http.Request) {
	if _, ok := shop.SellerShopID(w, r, h.pool); !ok {
		return
	}
	var in cardInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	if in.Name = strings.TrimSpace(in.Name); in.Name == "" {
		httpx.Error(w, http.StatusBadRequest, "name is required")
		return
	}
	if h.llm.Name() == "mock" {
		httpx.Error(w, http.StatusServiceUnavailable, "AI is not configured")
		return
	}
	ctx := r.Context()
	started := time.Now()
	rows, err := h.pool.Query(ctx, "SELECT name FROM categories ORDER BY id")
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	categories, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	system, err := h.systemPrompt(ctx, CardSystem)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	advice, err := generateCard(ctx, h.llm, system, cardUser(in, h.categoryName(ctx, in.CategoryID), categories), in, categories)
	status := "success"
	if err != nil {
		status = "error"
	}
	h.logRequest(ctx, auth.FromContext(ctx).UserID, nil, "card", status, started)
	if err != nil {
		log.Printf("ai card: provider error: %v", err)
		httpx.Error(w, http.StatusBadGateway, "AI provider error")
		return
	}
	httpx.JSON(w, http.StatusOK, advice)
}

// generateCard спрашивает модель ещё раз, если первый ответ не разобрать.
func generateCard(ctx context.Context, llm Client, system, user string, in cardInput, categories []string) (cardAdvice, error) {
	ctx, cancel := context.WithTimeout(ctx, llmTimeout)
	defer cancel()
	var last error
	for range 2 {
		text, err := llm.Complete(ctx, system, user)
		if err != nil {
			return cardAdvice{}, err
		}
		advice, err := parseCard(text, in, categories)
		if err == nil {
			return advice, nil
		}
		last = err
	}
	return cardAdvice{}, last
}

func parseCard(text string, in cardInput, categories []string) (cardAdvice, error) {
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end < start {
		return cardAdvice{}, errors.New("в ответе нет JSON")
	}
	var raw cardAdvice
	if err := json.Unmarshal([]byte(text[start:end+1]), &raw); err != nil {
		return cardAdvice{}, err
	}
	out := cardAdvice{Tips: []string{}, Attributes: []Attribute{}, Keywords: []string{}}
	for _, tip := range raw.Tips {
		if tip = oneLine(tip, 200); tip != "" && len(out.Tips) < maxCardTips {
			out.Tips = append(out.Tips, tip)
		}
	}
	for _, name := range categories {
		if strings.EqualFold(name, strings.TrimSpace(raw.Category)) {
			out.Category = name
		}
	}
	known := in.Name + "\n" + in.Brand + "\n" + in.Description + "\n" + strings.Join(in.Keywords, "\n")
	filled := map[string]bool{}
	for _, a := range in.Attributes {
		known += "\n" + a.Name + " " + a.Value
		filled[strings.ToLower(strings.TrimSpace(a.Name))] = strings.TrimSpace(a.Value) != ""
	}
	for _, a := range raw.Attributes {
		a = Attribute{Name: oneLine(a.Name, 60), Value: oneLine(a.Value, 150)}
		key := strings.ToLower(a.Name)
		if a.Name == "" || filled[key] || len(out.Attributes) == maxCardAttributes {
			continue
		}
		// Размеры, вес и другие числа модель знать не может: такое значение впишет продавец.
		if len(inventedNumbers(a.Value, numbers(known))) > 0 {
			a.Value = ""
		}
		filled[key] = true
		out.Attributes = append(out.Attributes, a)
	}
	for _, k := range raw.Keywords {
		k = strings.ToLower(oneLine(strings.ReplaceAll(k, ",", " "), 40))
		same := func(s string) bool { return strings.EqualFold(strings.TrimSpace(s), k) }
		if k != "" && !slices.ContainsFunc(in.Keywords, same) && !slices.Contains(out.Keywords, k) && len(out.Keywords) < maxCardKeywords {
			out.Keywords = append(out.Keywords, k)
		}
	}
	if len(out.Tips)+len(out.Attributes)+len(out.Keywords) == 0 {
		return cardAdvice{}, errors.New("в ответе нет предложений")
	}
	return out, nil
}

func oneLine(s string, limit int) string {
	return truncateRunes(strings.Join(strings.Fields(cleanText(s)), " "), limit)
}

func cardUser(in cardInput, category string, categories []string) string {
	var b strings.Builder
	or := func(s, empty string) string {
		if s = strings.TrimSpace(s); s == "" {
			return empty
		}
		return s
	}
	fmt.Fprintf(&b, "<товар>\nНазвание: %s\nКатегория: %s\nБренд: %s\nОписание: %s\n", truncateRunes(in.Name, 200),
		or(category, "не выбрана"), or(truncateRunes(in.Brand, 100), "не указан"), or(truncateRunes(in.Description, 2000), "нет"))
	fmt.Fprintf(&b, "Фотографий: %d\n", in.Photos)
	if in.Price > 0 {
		fmt.Fprintf(&b, "Цена: %s ₽\n", rubles(in.Price))
	} else {
		b.WriteString("Цена: не указана\n")
	}
	b.WriteString("Характеристики:\n")
	for _, a := range in.Attributes[:min(len(in.Attributes), 30)] {
		fmt.Fprintf(&b, "- %s: %s\n", truncateRunes(a.Name, 100), or(truncateRunes(a.Value, 200), "не заполнено"))
	}
	fmt.Fprintf(&b, "Ключевые слова: %s\n</товар>\nКатегории площадки: %s\nРазбери карточку.",
		or(truncateRunes(strings.Join(in.Keywords, ", "), 300), "нет"), strings.Join(categories, "; "))
	return b.String()
}
