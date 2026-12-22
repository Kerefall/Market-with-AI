package analytics

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"shopai/internal/httpx"
	"shopai/internal/shop"
)

// Forecast — на сколько дней хватит остатка, если товар продолжит продаваться так же.
type Forecast struct {
	ProductID int64   `json:"product_id"`
	Name      string  `json:"name"`
	Stock     int     `json:"stock"`
	Sold      int     `json:"sold"`      // продано за период
	Days      float64 `json:"days"`      // длина периода: до 30 дней, у нового товара меньше
	DaysLeft  *int    `json:"days_left"` // nil — продаж не было, прогноза нет
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// StockForecast считает прогноз по оплаченным заказам за последние 30 дней.
// Период не короче недели, иначе одна продажа нового товара давала бы слишком быстрый темп.
func StockForecast(ctx context.Context, db querier, shopID int64) ([]Forecast, error) {
	rows, err := db.Query(ctx, `WITH sold AS (
			SELECT oi.product_id, sum(oi.quantity) AS quantity, min(o.created_at) AS first_sale
			FROM order_items oi JOIN orders o ON o.id = oi.order_id
			WHERE o.shop_id = $1 AND o.status <> 'cancelled' AND (o.payment_status = 'paid' OR o.total_amount = 0)
				AND o.created_at >= now() - interval '30 days' GROUP BY oi.product_id
		), pace AS (
			SELECT p.id, p.name, p.stock, COALESCE(s.quantity, 0) AS quantity,
				GREATEST(7, LEAST(30, extract(epoch FROM now() - LEAST(p.created_at, s.first_sale)) / 86400)) AS days
			FROM products p LEFT JOIN sold s ON s.product_id = p.id
			WHERE p.shop_id = $1 AND p.deleted_at IS NULL)
		SELECT id, name, stock, quantity::int, days::float8,
			CASE WHEN quantity > 0 THEN floor(stock * days / quantity)::int END AS days_left
		FROM pace ORDER BY days_left NULLS LAST, id`, shopID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Forecast])
}

// StockForecast: GET /api/seller/stock-forecast
func (h *Handler) StockForecast(w http.ResponseWriter, r *http.Request) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	items, err := StockForecast(r.Context(), h.pool, shopID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, items)
}
