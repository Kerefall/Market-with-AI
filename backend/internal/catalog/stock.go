package catalog

import (
	"errors"
	"github.com/jackc/pgx/v5"
	"net/http"
	"shopai/internal/httpx"
	"shopai/internal/shop"
	"strings"
	"time"
)

type Movement struct {
	ID      int64     `json:"id"`
	Product string    `json:"product"`
	Delta   int       `json:"delta"`
	Kind    string    `json:"kind"`
	Note    string    `json:"note"`
	Date    time.Time `json:"date"`
}

func (h *Handler) Movements(w http.ResponseWriter, r *http.Request) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	limit, offset := httpx.Paging(r)
	rows, err := h.pool.Query(r.Context(), `SELECT m.id,p.name,m.delta,m.kind,m.note,m.created_at FROM stock_movements m JOIN products p ON p.id=m.product_id WHERE m.shop_id=$1 ORDER BY m.id DESC LIMIT $2 OFFSET $3`, shopID, limit, offset)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer rows.Close()
	items := []Movement{}
	for rows.Next() {
		var m Movement
		if err := rows.Scan(&m.ID, &m.Product, &m.Delta, &m.Kind, &m.Note, &m.Date); err != nil {
			httpx.Internal(w, err)
			return
		}
		items = append(items, m)
	}
	if err := rows.Err(); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "limit": limit, "offset": offset})
}

func (h *Handler) AdjustStock(w http.ResponseWriter, r *http.Request) { h.updateStock(w, r, false) }

func (h *Handler) updateStock(w http.ResponseWriter, r *http.Request, absolute bool) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		VariantID string `json:"variant_id"`
		Stock     *int   `json:"stock"`
		Quantity  int    `json:"quantity"`
		Kind      string `json:"kind"`
		Note      string `json:"note"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if absolute {
		if in.Stock == nil || *in.Stock < 0 || *in.Stock > 2147483647 {
			httpx.Error(w, 400, "invalid stock")
			return
		}
	} else if in.Quantity <= 0 || in.Quantity > 1000000 || (in.Kind != "receipt" && in.Kind != "writeoff") {
		httpx.Error(w, 400, "invalid stock operation")
		return
	}
	if len(in.Note) > 1000 {
		httpx.Error(w, 400, "note is too long")
		return
	}
	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var old int
	var variants []Variant
	err = tx.QueryRow(ctx, "SELECT stock,variant_rows FROM products WHERE id=$1 AND shop_id=$2 AND deleted_at IS NULL FOR UPDATE", id, shopID).Scan(&old, &variants)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, 404, "product not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if len(variants) > 0 {
		found := false
		for _, v := range variants {
			if v.ID == in.VariantID {
				old = v.Stock
				found = true
				break
			}
		}
		if !found {
			httpx.Error(w, 400, "product variant is required")
			return
		}
	}
	delta := in.Quantity
	if in.Kind == "writeoff" {
		delta = -delta
	}
	if absolute {
		delta = *in.Stock - old
		in.Kind = "adjustment"
	}
	stock := old + delta
	if len(variants) > 0 && delta > 0 && stock > maxStock {
		httpx.Error(w, 400, "invalid stock")
		return
	}
	if stock < 0 || stock > 2147483647 {
		httpx.Error(w, 409, "not enough stock")
		return
	}
	if err = AdjustVariantStock(ctx, tx, id, in.VariantID, delta); err != nil {
		httpx.Internal(w, err)
		return
	}
	if delta != 0 {
		if _, err = tx.Exec(ctx, "INSERT INTO stock_movements (shop_id,product_id,delta,kind,note) VALUES ($1,$2,$3,$4,$5)", shopID, id, delta, in.Kind, strings.TrimSpace(in.Note)); err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	if err = tx.Commit(ctx); err != nil {
		httpx.Internal(w, err)
		return
	}
	product, err := h.own(ctx, shopID, id)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, product)
}
