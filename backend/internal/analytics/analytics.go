package analytics

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"shopai/internal/httpx"
	"shopai/internal/shop"
)

type Handler struct{ pool *pgxpool.Pool }

func NewHandler(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool} }

type TopProduct struct {
	ProductID int64   `json:"product_id"`
	Name      string  `json:"name"`
	Sold      int     `json:"sold"`
	Revenue   float64 `json:"revenue"`
}

type DayStat struct {
	Date    string  `json:"date"`
	Orders  int     `json:"orders"`
	Revenue float64 `json:"revenue"`
}

type NoSale struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
}
type Result struct {
	Funnel   map[string]int `json:"funnel"`
	From     string         `json:"from"`
	To       string         `json:"to"`
	Statuses map[string]int `json:"orders_by_status"`
	NoSales  []NoSale       `json:"no_sales_products"`
	// Прибыль считается по товарам с известной себестоимостью; nil — она не указана ни у одного проданного.
	Profit *float64 `json:"profit"`
	// Сколько проданных штук в прибыль не вошло: у товара нет себестоимости.
	ProfitMissing int `json:"profit_missing_units"`

	Days        int          `json:"days"`
	Revenue     float64      `json:"revenue"`
	OrdersCount int          `json:"orders_count"`
	AvgCheck    float64      `json:"avg_check"`
	LowStock    int          `json:"low_stock_products"`
	TopProducts []TopProduct `json:"top_products"`
	ByDay       []DayStat    `json:"by_day"`
}

// Get: GET /api/seller/analytics?days=30. Отменённые заказы в выручку и счётчики не входят.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	days := httpx.QueryInt(r, "days", 30)
	if days < 1 || days > 365 {
		days = 30
	}
	ctx := r.Context()
	now := time.Now().UTC()
	until := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)
	from := until.AddDate(0, 0, -days)
	if raw := r.URL.Query().Get("from"); raw != "" || r.URL.Query().Get("to") != "" {
		var err error
		from, err = time.Parse("2006-01-02", raw)
		end, e := time.Parse("2006-01-02", r.URL.Query().Get("to"))
		until = end.AddDate(0, 0, 1)
		if err != nil || e != nil || !until.After(from) || until.Sub(from) > 366*24*time.Hour {
			httpx.Error(w, 400, "invalid analytics period")
			return
		}
		days = int(until.Sub(from).Hours() / 24)
	}
	res := Result{Funnel: map[string]int{}, Days: days, From: from.Format("2006-01-02"), To: until.AddDate(0, 0, -1).Format("2006-01-02"), Statuses: map[string]int{}, NoSales: []NoSale{}, TopProducts: []TopProduct{}, ByDay: []DayStat{}}

	err := h.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(total_amount), 0)::float8, COUNT(*) FROM orders
		 WHERE shop_id = $1 AND status <> 'cancelled' AND (payment_status='paid' OR total_amount=0) AND created_at >= $2 AND created_at < $3`,
		shopID, from, until).Scan(&res.Revenue, &res.OrdersCount)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if res.OrdersCount > 0 {
		res.AvgCheck = res.Revenue / float64(res.OrdersCount)
	}

	// Скидка заказа делится между товарами пропорционально, как и в выручке по товарам.
	err = h.pool.QueryRow(ctx, `SELECT
			sum(quantity * (unit_price * share - cost)) FILTER (WHERE cost IS NOT NULL)::float8,
			COALESCE(sum(quantity) FILTER (WHERE cost IS NULL), 0)::int
		FROM (SELECT oi.quantity, oi.unit_price, COALESCE(oi.unit_cost, p.cost) AS cost,
				CASE WHEN o.total_amount + o.discount_amount > 0 THEN o.total_amount / (o.total_amount + o.discount_amount) ELSE 0 END AS share
			FROM order_items oi JOIN orders o ON o.id = oi.order_id JOIN products p ON p.id = oi.product_id
			WHERE o.shop_id = $1 AND o.status <> 'cancelled' AND (o.payment_status = 'paid' OR o.total_amount = 0)
				AND o.created_at >= $2 AND o.created_at < $3) sold`, shopID, from, until).Scan(&res.Profit, &res.ProfitMissing)
	if err != nil {
		httpx.Internal(w, err)
		return
	}

	err = h.pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM products WHERE shop_id = $1 AND deleted_at IS NULL AND stock <= 5", shopID).Scan(&res.LowStock)
	if err != nil {
		httpx.Internal(w, err)
		return
	}

	sortColumn := "4 DESC,3 DESC"
	if r.URL.Query().Get("sort") == "sold" {
		sortColumn = "3 DESC,4 DESC"
	}
	rows, err := h.pool.Query(ctx,
		`SELECT oi.product_id, MAX(oi.product_name), SUM(oi.quantity)::int, SUM(oi.quantity * oi.unit_price * CASE WHEN o.total_amount+o.discount_amount>0 THEN o.total_amount/(o.total_amount+o.discount_amount) ELSE 0 END)::float8
		 FROM order_items oi JOIN orders o ON o.id = oi.order_id
		 WHERE o.shop_id = $1 AND o.status <> 'cancelled' AND (o.payment_status='paid' OR o.total_amount=0) AND o.created_at >= $2 AND o.created_at < $3
		 GROUP BY oi.product_id ORDER BY `+sortColumn+` LIMIT 5`, shopID, from, until)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	for rows.Next() {
		var t TopProduct
		if err := rows.Scan(&t.ProductID, &t.Name, &t.Sold, &t.Revenue); err != nil {
			rows.Close()
			httpx.Internal(w, err)
			return
		}
		res.TopProducts = append(res.TopProducts, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		httpx.Internal(w, err)
		return
	}

	rows, err = h.pool.Query(ctx,
		`SELECT to_char(created_at, 'YYYY-MM-DD'), COUNT(*)::int, SUM(total_amount)::float8
		 FROM orders
		 WHERE shop_id = $1 AND status <> 'cancelled' AND (payment_status='paid' OR total_amount=0) AND created_at >= $2 AND created_at < $3
		 GROUP BY 1 ORDER BY 1`, shopID, from, until)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	for rows.Next() {
		var d DayStat
		if err := rows.Scan(&d.Date, &d.Orders, &d.Revenue); err != nil {
			rows.Close()
			httpx.Internal(w, err)
			return
		}
		res.ByDay = append(res.ByDay, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		httpx.Internal(w, err)
		return
	}
	rows, err = h.pool.Query(ctx, "SELECT status,count(*)::int FROM orders WHERE shop_id=$1 AND created_at>=$2 AND created_at<$3 GROUP BY status", shopID, from, until)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	for rows.Next() {
		var status string
		var count int
		if err = rows.Scan(&status, &count); err != nil {
			break
		}
		res.Statuses[status] = count
	}
	rows.Close()
	if err == nil {
		err = rows.Err()
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	rows, err = h.pool.Query(ctx, "SELECT p.id,p.name,COALESCE(c.name,'') FROM products p LEFT JOIN categories c ON c.id=p.category_id WHERE p.shop_id=$1 AND p.deleted_at IS NULL AND p.status='published' AND NOT p.is_hidden AND NOT EXISTS(SELECT 1 FROM order_items oi JOIN orders o ON o.id=oi.order_id WHERE oi.product_id=p.id AND o.status<>'cancelled' AND (o.payment_status='paid' OR o.total_amount=0) AND o.created_at>=$2 AND o.created_at<$3) ORDER BY p.id LIMIT 100", shopID, from, until)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	for rows.Next() {
		var item NoSale
		if err = rows.Scan(&item.ID, &item.Name, &item.Category); err != nil {
			break
		}
		res.NoSales = append(res.NoSales, item)
	}
	rows.Close()
	if err == nil {
		err = rows.Err()
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	rows, err = h.pool.Query(ctx, "SELECT event,count(DISTINCT session_id)::int FROM shop_events WHERE shop_id=$1 AND created_at>=$2 AND created_at<$3 GROUP BY event", shopID, from, until)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	for rows.Next() {
		var event string
		var count int
		if err = rows.Scan(&event, &count); err != nil {
			break
		}
		res.Funnel[event] = count
	}
	rows.Close()
	if err == nil {
		err = rows.Err()
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}
