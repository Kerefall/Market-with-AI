package catalog

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"shopai/internal/httpx"
)

const relatedLimit = 5

// Related: GET /api/catalog/products/{id}/related — что ещё покупали в тех же заказах.
// Если таких заказов нет, возвращает популярное в этом магазине (basis = popular).
func (h *Handler) Related(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()
	var shopID int64
	err := h.pool.QueryRow(ctx, "SELECT p.shop_id FROM products p JOIN shops s ON s.id = p.shop_id WHERE "+visible+" AND p.id = $1", id).Scan(&shopID)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "product not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	const paid = "o.status <> 'cancelled' AND (o.payment_status = 'paid' OR o.total_amount = 0)"
	basis := "together"
	items, err := h.queryProducts(ctx, "SELECT "+productCols+` FROM products p JOIN shops s ON s.id = p.shop_id JOIN (
			SELECT other.product_id, count(DISTINCT o.id) AS orders FROM order_items this JOIN orders o ON o.id = this.order_id
			JOIN order_items other ON other.order_id = o.id AND other.product_id <> this.product_id
			WHERE this.product_id = $1 AND `+paid+` GROUP BY other.product_id) t ON t.product_id = p.id
		WHERE `+visible+" AND p.stock > 0 AND p.shop_id = $2 ORDER BY t.orders DESC, p.id DESC LIMIT $3", id, shopID, relatedLimit)
	if err == nil && len(items) == 0 {
		basis = "popular"
		items, err = h.queryProducts(ctx, "SELECT "+productCols+` FROM products p JOIN shops s ON s.id = p.shop_id JOIN (
				SELECT oi.product_id, sum(oi.quantity) AS sold FROM order_items oi JOIN orders o ON o.id = oi.order_id
				WHERE o.shop_id = $2 AND `+paid+` GROUP BY oi.product_id) t ON t.product_id = p.id
			WHERE `+visible+" AND p.stock > 0 AND p.shop_id = $2 AND p.id <> $1 ORDER BY t.sold DESC, p.id DESC LIMIT $3", id, shopID, relatedLimit)
	}
	if err == nil {
		err = h.publicPrices(ctx, items)
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"basis": basis, "items": items})
}
