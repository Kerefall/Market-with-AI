package promotion

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"math"
	"net/http"
	"regexp"
	"shopai/internal/catalog"
	"shopai/internal/httpx"
	"shopai/internal/shop"
	"strings"
	"time"
	"unicode/utf8"
)

type Handler struct{ pool *pgxpool.Pool }

func NewHandler(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool} }

var ErrPromo = errors.New("promo code is unavailable or conditions are not met")
var codePattern = regexp.MustCompile(`^[A-Z0-9_-]{1,32}$`)

// И предпросмотр, и заказ используют одну серверную проверку промокода.
func Discount(ctx context.Context, tx pgx.Tx, shopID int64, code string, total float64, consume bool) (float64, error) {
	if code == "" {
		return 0, nil
	}
	var id int64
	var percent, used, limit int
	var min float64
	err := tx.QueryRow(ctx, "SELECT id,discount_percent,min_amount::float8,used_count,usage_limit FROM promotions WHERE shop_id=$1 AND code=$2 AND active AND starts_at<=now() AND ends_at>now() FOR UPDATE", shopID, strings.ToUpper(strings.TrimSpace(code))).Scan(&id, &percent, &min, &used, &limit)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrPromo
	}
	if err != nil {
		return 0, err
	}
	// Сумма строк в float64 может оказаться на доли копейки меньше порога.
	total = math.Round(total*100) / 100
	if total < min || used >= limit {
		return 0, ErrPromo
	}
	if consume {
		if _, err = tx.Exec(ctx, "UPDATE promotions SET used_count=used_count+1 WHERE id=$1", id); err != nil {
			return 0, err
		}
	}
	return math.Round(total*float64(percent)) / 100, nil
}

// Release возвращает использование промокода при отмене заказа.
func Release(ctx context.Context, tx pgx.Tx, orderID int64) error {
	_, err := tx.Exec(ctx, `UPDATE promotions p SET used_count=GREATEST(p.used_count-1,0) FROM orders o
	 WHERE o.id=$1 AND o.promo_code<>'' AND p.shop_id=o.shop_id AND p.code=o.promo_code`, orderID)
	return err
}
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	rows, err := h.pool.Query(r.Context(), "SELECT to_jsonb(p) FROM promotions p WHERE shop_id=$1 ORDER BY created_at DESC LIMIT 100", shopID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer rows.Close()
	items := []json.RawMessage{}
	for rows.Next() {
		var item json.RawMessage
		if err = rows.Scan(&item); err != nil {
			httpx.Internal(w, err)
			return
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, items)
}
func (h *Handler) Save(w http.ResponseWriter, r *http.Request) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	var in struct {
		Name    string    `json:"name"`
		Code    string    `json:"code"`
		Percent int       `json:"discount_percent"`
		Min     float64   `json:"min_amount"`
		Starts  time.Time `json:"starts_at"`
		Ends    time.Time `json:"ends_at"`
		Limit   int       `json:"usage_limit"`
		Active  bool      `json:"active"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	if in.Starts.IsZero() {
		in.Starts = time.Now()
	}
	if utf8.RuneCountInString(in.Name) < 1 || utf8.RuneCountInString(in.Name) > 100 || !codePattern.MatchString(in.Code) || in.Percent < 1 || in.Percent > 100 || in.Min < 0 || math.IsNaN(in.Min) || math.IsInf(in.Min, 0) || in.Limit < 1 || in.Limit > 1000000 || !in.Ends.After(in.Starts) {
		httpx.Error(w, 400, "invalid promotion fields")
		return
	}
	var result json.RawMessage
	var err error
	if r.Method == http.MethodPost {
		err = h.pool.QueryRow(r.Context(), `INSERT INTO promotions(shop_id,name,code,discount_percent,min_amount,starts_at,ends_at,usage_limit,active) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING to_jsonb(promotions)`, shopID, in.Name, in.Code, in.Percent, in.Min, in.Starts, in.Ends, in.Limit, in.Active).Scan(&result)
	} else {
		id, valid := httpx.IDParam(w, r, "id")
		if !valid {
			return
		}
		err = h.pool.QueryRow(r.Context(), `UPDATE promotions SET name=$3,code=$4,discount_percent=$5,min_amount=$6,starts_at=$7,ends_at=$8,usage_limit=$9,active=$10 WHERE id=$1 AND shop_id=$2 RETURNING to_jsonb(promotions)`, id, shopID, in.Name, in.Code, in.Percent, in.Min, in.Starts, in.Ends, in.Limit, in.Active).Scan(&result)
	}
	if httpx.PgCode(err) == "23505" {
		httpx.Error(w, 409, "promo code already exists")
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, 404, "promotion not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, result)
}
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	tag, err := h.pool.Exec(r.Context(), "DELETE FROM promotions WHERE id=$1 AND shop_id=$2", id, shopID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, 404, "promotion not found")
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) Quote(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ShopID int64  `json:"shop_id"`
		Code   string `json:"code"`
		Items  []struct {
			ProductID int64  `json:"product_id"`
			VariantID string `json:"variant_id"`
			Quantity  int    `json:"quantity"`
		} `json:"items"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if len(in.Items) < 1 || len(in.Items) > 50 || in.ShopID < 1 || !codePattern.MatchString(strings.ToUpper(strings.TrimSpace(in.Code))) {
		httpx.Error(w, 400, "invalid promotion request")
		return
	}
	quantities := map[int64]int{}
	for _, it := range in.Items {
		if it.ProductID < 1 || it.Quantity < 1 || it.Quantity > 1000 {
			httpx.Error(w, 400, "invalid item")
			return
		}
		quantities[it.ProductID] += it.Quantity
	}
	ids := []int64{}
	for id, qty := range quantities {
		if qty > 1000 {
			httpx.Error(w, 400, "invalid item")
			return
		}
		ids = append(ids, id)
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	rows, err := tx.Query(r.Context(), "SELECT p.id,effective_product_price(p.id,p.price,now())::float8,p.stock,effective_product_variants(p.id,p.variant_rows,now()) FROM products p JOIN shops s ON s.id=p.shop_id WHERE p.id=ANY($1) AND p.shop_id=$2 AND p.status='published' AND NOT p.is_hidden AND p.deleted_at IS NULL AND s.status='approved' AND seller_active(s.owner_id)", ids, in.ShopID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	total := 0.0
	count := 0
	for rows.Next() {
		var id int64
		var price float64
		var stock int
		var variants []catalog.Variant
		if err = rows.Scan(&id, &price, &stock, &variants); err != nil {
			rows.Close()
			httpx.Internal(w, err)
			return
		}
		if quantities[id] > stock {
			rows.Close()
			httpx.Error(w, 409, "not enough stock")
			return
		}
		if len(variants) == 0 {
			total += price * float64(quantities[id])
		} else {
			used := map[string]int{}
			for _, item := range in.Items {
				if item.ProductID != id {
					continue
				}
				found := false
				for _, v := range variants {
					if v.ID == item.VariantID {
						used[v.ID] += item.Quantity
						if used[v.ID] > v.Stock {
							rows.Close()
							httpx.Error(w, 409, "not enough stock")
							return
						}
						total += v.Price * float64(item.Quantity)
						found = true
						break
					}
				}
				if !found {
					rows.Close()
					httpx.Error(w, 400, "product variant is required")
					return
				}
			}
		}
		count++
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if count != len(ids) {
		httpx.Error(w, 400, "some products are unavailable")
		return
	}
	discount, err := Discount(r.Context(), tx, in.ShopID, in.Code, total, false)
	if errors.Is(err, ErrPromo) {
		httpx.Error(w, 400, ErrPromo.Error())
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, map[string]any{"subtotal": total, "discount_amount": discount, "total": total - discount, "code": strings.ToUpper(strings.TrimSpace(in.Code))})
}
