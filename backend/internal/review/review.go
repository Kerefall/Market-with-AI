package review

import (
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"shopai/internal/auth"
	"shopai/internal/httpx"
	"strings"
	"unicode/utf8"
)

type Handler struct{ pool *pgxpool.Pool }

func NewHandler(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool} }

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT jsonb_build_object('id',r.id,'rating',r.rating,'body',r.body,'created_at',r.created_at,'author',COALESCE(NULLIF(u.display_name,''),'Покупатель')) FROM reviews r JOIN users u ON u.id=r.user_id WHERE r.product_id=$1 AND r.status='published' ORDER BY r.created_at DESC LIMIT 100`, id)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	items := []json.RawMessage{}
	for rows.Next() {
		var item json.RawMessage
		if err = rows.Scan(&item); err != nil {
			rows.Close()
			httpx.Internal(w, err)
			return
		}
		items = append(items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	var average float64
	var count int
	if err = h.pool.QueryRow(r.Context(), "SELECT COALESCE(avg(rating),0)::float8,count(*) FROM reviews WHERE product_id=$1 AND status='published'", id).Scan(&average, &count); err != nil {
		httpx.Internal(w, err)
		return
	}
	var canReview bool
	var mine json.RawMessage
	if claims := auth.FromContext(r.Context()); claims != nil {
		if err = h.pool.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM orders o JOIN order_items oi ON oi.order_id=o.id WHERE o.buyer_id=$1 AND oi.product_id=$2 AND o.status='delivered')", claims.UserID, id).Scan(&canReview); err != nil {
			httpx.Internal(w, err)
			return
		}
		err = h.pool.QueryRow(r.Context(), "SELECT to_jsonb(r) FROM reviews r WHERE user_id=$1 AND product_id=$2", claims.UserID, id).Scan(&mine)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			httpx.Internal(w, err)
			return
		}
	}
	httpx.JSON(w, 200, map[string]any{"items": items, "average": average, "count": count, "can_review": canReview, "mine": mine})
}
func (h *Handler) Save(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Rating int    `json:"rating"`
		Body   string `json:"body"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Body = strings.TrimSpace(in.Body)
	if in.Rating < 1 || in.Rating > 5 || utf8.RuneCountInString(in.Body) < 1 || utf8.RuneCountInString(in.Body) > 2000 {
		httpx.Error(w, 400, "invalid review")
		return
	}
	user := auth.FromContext(r.Context()).UserID
	var eligible bool
	err := h.pool.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM orders o JOIN order_items oi ON oi.order_id=o.id WHERE o.buyer_id=$1 AND oi.product_id=$2 AND o.status='delivered')", user, id).Scan(&eligible)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if !eligible {
		httpx.Error(w, 403, "review requires a delivered purchase")
		return
	}
	var result json.RawMessage
	err = h.pool.QueryRow(r.Context(), `INSERT INTO reviews(user_id,product_id,rating,body) VALUES($1,$2,$3,$4) ON CONFLICT(product_id,user_id) DO UPDATE SET rating=EXCLUDED.rating,body=EXCLUDED.body,status='pending',reason='',created_at=now() RETURNING to_jsonb(reviews)`, user, id, in.Rating, in.Body).Scan(&result)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, result)
}
func (h *Handler) AdminList(w http.ResponseWriter, r *http.Request) {
	limit, offset := httpx.Paging(r)
	rows, err := h.pool.Query(r.Context(), `SELECT to_jsonb(r)||jsonb_build_object('product_name',p.name,'shop_name',s.name,'author',COALESCE(NULLIF(u.display_name,''),'Покупатель')) FROM reviews r JOIN products p ON p.id=r.product_id JOIN shops s ON s.id=p.shop_id JOIN users u ON u.id=r.user_id WHERE ($1='' OR r.status=$1) ORDER BY r.created_at DESC LIMIT $2 OFFSET $3`, r.URL.Query().Get("status"), limit, offset)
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
func (h *Handler) Moderate(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if in.Status != "published" && in.Status != "rejected" {
		httpx.Error(w, 400, "invalid review status")
		return
	}
	if in.Status == "rejected" && strings.TrimSpace(in.Reason) == "" {
		httpx.Error(w, 400, "reason is required when rejecting")
		return
	}
	tag, err := h.pool.Exec(r.Context(), "UPDATE reviews SET status=$2,reason=$3 WHERE id=$1", id, in.Status, strings.TrimSpace(in.Reason))
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, 404, "review not found")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": in.Status})
}
