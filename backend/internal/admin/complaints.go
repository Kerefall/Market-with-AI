package admin

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"shopai/internal/auth"
	"shopai/internal/httpx"
	"shopai/internal/shop"
)

// Жаловаться можно только на то, что видно покупателям.
var complaintTargets = map[string]string{
	"product": "SELECT EXISTS(SELECT 1 FROM products p JOIN shops s ON s.id=p.shop_id WHERE p.id=$1 AND " + shop.PublicProductSQL + ")",
	"shop":    "SELECT EXISTS(SELECT 1 FROM shops s WHERE s.id=$1 AND " + shop.PublicSQL + ")",
	"review":  "SELECT EXISTS(SELECT 1 FROM reviews r JOIN products p ON p.id=r.product_id JOIN shops s ON s.id=p.shop_id WHERE r.id=$1 AND r.status='published' AND " + shop.PublicProductSQL + ")",
}
var complaintReasons = []string{"fake", "prohibited", "fraud", "offensive", "other"}

// Complain: POST /api/complaints {"kind":"product|shop|review","id":1,"reason":"...","comment":"..."}
func (h *Handler) Complain(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind    string `json:"kind"`
		ID      int64  `json:"id"`
		Reason  string `json:"reason"`
		Comment string `json:"comment"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Comment = strings.TrimSpace(in.Comment)
	visible, known := complaintTargets[in.Kind]
	if !known || !slices.Contains(complaintReasons, in.Reason) || utf8.RuneCountInString(in.Comment) > 1000 ||
		in.Reason == "other" && in.Comment == "" {
		httpx.Error(w, http.StatusBadRequest, "invalid complaint")
		return
	}
	var ok bool
	if err := h.pool.QueryRow(r.Context(), visible, in.ID).Scan(&ok); err != nil {
		httpx.Internal(w, err)
		return
	}
	if !ok {
		httpx.Error(w, http.StatusNotFound, "complaint target not found")
		return
	}
	var user *int64
	if claims := auth.FromContext(r.Context()); claims != nil {
		user = &claims.UserID
	}
	// Повторная жалоба того же человека, пока первая не разобрана, ничего не добавляет.
	if _, err := h.pool.Exec(r.Context(), `INSERT INTO complaints (product_id, shop_id, review_id, user_id, reason, comment)
		VALUES (CASE WHEN $1='product' THEN $2::bigint END, CASE WHEN $1='shop' THEN $2::bigint END,
			CASE WHEN $1='review' THEN $2::bigint END, $3, $4, $5) ON CONFLICT DO NOTHING`,
		in.Kind, in.ID, user, in.Reason, in.Comment); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]string{"status": "pending"})
}

// Complaints: GET /api/admin/complaints?status=pending
func (h *Handler) Complaints(w http.ResponseWriter, r *http.Request) {
	limit, offset := httpx.Paging(r)
	h.list(w, r, `SELECT to_jsonb(c) || jsonb_build_object(
			'kind', CASE WHEN c.product_id IS NOT NULL THEN 'product' WHEN c.shop_id IS NOT NULL THEN 'shop' ELSE 'review' END,
			'target_name', COALESCE(p.name, s.name, rp.name),
			'target_text', COALESCE(p.description, s.description, rv.body),
			'target_status', COALESCE(p.status, s.status, rv.status),
			'target_product_id', COALESCE(p.id, rp.id),
			'author', COALESCE(u.email, ''))
		FROM complaints c LEFT JOIN products p ON p.id = c.product_id LEFT JOIN shops s ON s.id = c.shop_id
		LEFT JOIN reviews rv ON rv.id = c.review_id LEFT JOIN products rp ON rp.id = rv.product_id
		LEFT JOIN users u ON u.id = c.user_id
		WHERE ($1 = '' OR c.status = $1) ORDER BY (c.status = 'pending') DESC, c.id DESC LIMIT $2 OFFSET $3`,
		r.URL.Query().Get("status"), limit, offset)
}

// ResolveComplaint: PATCH /api/admin/complaints/{id} {"status":"accepted|dismissed","reason":"..."}
// Принятая жалоба сразу снимает товар или отзыв с витрины, а магазин блокирует.
func (h *Handler) ResolveComplaint(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, []string{"accepted", "dismissed"}, func(ctx context.Context, tx pgx.Tx, id, moderator int64, in decisionInput) error {
		var status string
		var product, shopID, review *int64
		if err := tx.QueryRow(ctx, "SELECT status, product_id, shop_id, review_id FROM complaints WHERE id = $1 FOR UPDATE", id).
			Scan(&status, &product, &shopID, &review); err != nil {
			return noRows(err)
		}
		if status != "pending" {
			return &httpErr{http.StatusConflict, "complaint already resolved"}
		}
		if in.Decision == "accepted" {
			var err error
			switch {
			case product != nil:
				err = decideProduct(ctx, tx, *product, moderator, decisionInput{Decision: "rejected", Reason: in.Reason})
			case shopID != nil:
				err = decideShop(ctx, tx, *shopID, moderator, decisionInput{Decision: "blocked", Reason: in.Reason})
			default:
				err = decideReview(ctx, tx, *review, moderator, decisionInput{Decision: "rejected", Reason: in.Reason})
			}
			if err != nil {
				return err
			}
			// Остальные жалобы на тот же объект решены этим же действием.
			_, err = tx.Exec(ctx, `UPDATE complaints SET status = 'accepted', resolution = $4
				WHERE status = 'pending' AND (product_id = $1 OR shop_id = $2 OR review_id = $3)`, product, shopID, review, in.Reason)
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE complaints SET status = 'dismissed', resolution = $2 WHERE id = $1", id, in.Reason)
		return err
	})
}
