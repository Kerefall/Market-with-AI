package ai

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"shopai/internal/auth"
	"shopai/internal/httpx"
	"shopai/internal/shop"
)

// ShopText: POST /api/ai/shop — описание магазина по названию, черновику и товарам.
func (h *Handler) ShopText(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		New         bool   `json:"new"`
	}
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
	var products []string
	// Новому магазину товары текущего не приписываем.
	if !in.New {
		shopID, ok := shop.SellerShopID(w, r, h.pool)
		if !ok {
			return
		}
		rows, err := h.pool.Query(ctx, "SELECT name FROM products WHERE shop_id = $1 AND deleted_at IS NULL AND status = 'published' ORDER BY id DESC LIMIT 15", shopID)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		if products, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	system, err := h.systemPrompt(ctx, ShopSystem)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	user := fmt.Sprintf("<магазин>\nНазвание: %s\nЧерновик описания: %s\nТовары: %s\n</магазин>\nНапиши описание магазина.",
		truncateRunes(in.Name, 200), truncateRunes(in.Description, 1000), strings.Join(products, "; "))
	text, problems, err := generateChecked(ctx, h.llm, system, user, func(s string) []string {
		out := commonProblems(s, user)
		if bad := inventedNumbers(s, numbers(user)); len(bad) > 0 {
			out = append(out, "этих чисел нет в данных: "+strings.Join(bad, ", "))
		}
		return out
	})
	status := "success"
	if err != nil {
		status = "error"
	} else if len(problems) > 0 {
		log.Printf("ai shop: остались замечания: %s", strings.Join(problems, "; "))
	}
	h.logRequest(ctx, auth.FromContext(ctx).UserID, nil, "shop", status, started)
	if err != nil {
		log.Printf("ai shop: provider error: %v", err)
		httpx.Error(w, http.StatusBadGateway, "AI provider error")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"description": truncateRunes(text, 1000)})
}
