package ai

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"shopai/internal/analytics"
)

// Столько товаров помещается в запрос к модели; первыми идут те, что продаются или заканчиваются.
const maxContextProducts = 60

// soonDays — за сколько дней до конца остатка предупреждать продавца.
const soonDays = 14

// sellerSummary — короткая сводка магазина и таблица товаров, по которой Люся отвечает продавцу.
// Продажи считаются так же, как в разделе «Аналитика»: только оплаченные заказы.
func sellerSummary(ctx context.Context, tx pgx.Tx, shopID int64) (summary, products string, err error) {
	var revenue float64
	var orders, total, low int
	if err = tx.QueryRow(ctx, `SELECT COALESCE(sum(total_amount), 0)::float8, count(*) FROM orders
		WHERE shop_id = $1 AND status <> 'cancelled' AND (payment_status = 'paid' OR total_amount = 0)
		AND created_at >= now() - interval '7 days'`, shopID).Scan(&revenue, &orders); err != nil {
		return
	}
	if err = tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE stock <= 5) FROM products
		WHERE shop_id = $1 AND deleted_at IS NULL`, shopID).Scan(&total, &low); err != nil {
		return
	}
	forecast, err := analytics.StockForecast(ctx, tx, shopID)
	if err != nil {
		return
	}
	daysLeft := map[int64]int{}
	var soon []string
	for _, f := range forecast {
		if f.DaysLeft == nil {
			continue
		}
		daysLeft[f.ProductID] = *f.DaysLeft
		if f.Stock > 5 && *f.DaysLeft <= soonDays && len(soon) < 5 {
			soon = append(soon, fmt.Sprintf("%s (хватит примерно на %d дн.)", strings.Join(strings.Fields(f.Name), " "), *f.DaysLeft))
		}
	}
	rows, err := tx.Query(ctx, `WITH sold AS (
			SELECT oi.product_id, sum(oi.quantity) AS month,
				COALESCE(sum(oi.quantity) FILTER (WHERE o.created_at >= now() - interval '7 days'), 0) AS week
			FROM order_items oi JOIN orders o ON o.id = oi.order_id
			WHERE o.shop_id = $1 AND o.status <> 'cancelled' AND (o.payment_status = 'paid' OR o.total_amount = 0)
				AND o.created_at >= now() - interval '30 days' GROUP BY oi.product_id)
		SELECT p.id, p.name, effective_product_price(p.id, p.price, now())::float8, p.stock,
			CASE WHEN p.status = 'published' AND p.is_hidden THEN 'скрыт' WHEN p.status = 'published' THEN 'на витрине'
				WHEN p.status = 'pending' THEN 'на модерации' WHEN p.status = 'rejected' THEN 'отклонён' ELSE 'черновик' END,
			COALESCE(s.week, 0)::int, COALESCE(s.month, 0)::int
		FROM products p LEFT JOIN sold s ON s.product_id = p.id
		WHERE p.shop_id = $1 AND p.deleted_at IS NULL
		ORDER BY p.stock <= 5 DESC, COALESCE(s.month, 0) DESC, p.id LIMIT $2`, shopID, maxContextProducts)
	if err != nil {
		return
	}
	defer rows.Close()
	var table strings.Builder
	var ending []string
	best, bestSold := "", 0
	for rows.Next() {
		var id int64
		var name, status string
		var price float64
		var stock, week, month int
		if err = rows.Scan(&id, &name, &price, &stock, &status, &week, &month); err != nil {
			return
		}
		name = strings.Join(strings.Fields(name), " ")
		fmt.Fprintf(&table, "- %s; цена %s ₽; остаток %d; %s; продано за 7 дней %d, за 30 дней %d",
			name, strconv.FormatFloat(price, 'f', -1, 64), stock, status, week, month)
		if days, ok := daysLeft[id]; ok && stock > 0 {
			fmt.Fprintf(&table, "; остатка хватит примерно на %d дн.", days)
		}
		table.WriteString("\n")
		if stock <= 5 && len(ending) < 5 {
			ending = append(ending, fmt.Sprintf("%s (%d шт.)", name, stock))
		}
		if month > bestSold {
			best, bestSold = name, month
		}
	}
	if err = rows.Err(); err != nil {
		return
	}
	summary = fmt.Sprintf("За последние 7 дней оплачено заказов: %d, выручка %.2f ₽. Товаров в магазине: %d, с остатком 5 шт. или меньше: %d.",
		orders, revenue, total, low)
	if len(ending) > 0 {
		summary += "\nЗаканчиваются: " + strings.Join(ending, ", ") + "."
	}
	if len(soon) > 0 {
		summary += "\nСкоро закончатся при нынешних продажах: " + strings.Join(soon, ", ") + "."
	}
	if best != "" {
		summary += fmt.Sprintf("\nЛучше всего за 30 дней продаётся «%s»: %d шт.", best, bestSold)
	}
	return summary, table.String(), nil
}
