package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"shopai/internal/auth"
	"shopai/internal/httpx"
	"shopai/internal/notify"
)

// decisionInput. Version — версия содержимого, которую видел администратор: если автор успел изменить
// запись, решение отклоняется. Без версии проверка пропускается (скрипты и старые клиенты).
type decisionInput struct {
	Decision string `json:"decision"`
	Status   string `json:"status"` // то же решение в методах PATCH
	Reason   string `json:"reason"`
	Version  *int   `json:"version"`
}

type httpErr struct {
	status int
	msg    string
}

func (e *httpErr) Error() string { return e.msg }

var (
	errNotFound = &httpErr{http.StatusNotFound, "moderation item not found"}
	errChanged  = &httpErr{http.StatusConflict, "content changed since review"}
	errDraft    = &httpErr{http.StatusConflict, "draft cannot be moderated"}
)

// decide разбирает решение и выполняет его в транзакции вместе с записью в журнал и письмом автору.
func (h *Handler) decide(w http.ResponseWriter, r *http.Request, allowed []string,
	apply func(ctx context.Context, tx pgx.Tx, id, moderator int64, in decisionInput) error) {
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	var in decisionInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	if in.Decision == "" {
		in.Decision = in.Status
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if !slices.Contains(allowed, in.Decision) {
		httpx.Error(w, http.StatusBadRequest, "decision must be one of: "+strings.Join(allowed, ", "))
		return
	}
	if (in.Decision == "rejected" || in.Decision == "blocked" || in.Decision == "accepted") && in.Reason == "" {
		httpx.Error(w, http.StatusBadRequest, "reason is required when rejecting")
		return
	}
	if utf8.RuneCountInString(in.Reason) > 2000 {
		httpx.Error(w, http.StatusBadRequest, "reason is too long")
		return
	}
	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if err = apply(ctx, tx, id, auth.FromContext(ctx).UserID, in); err == nil {
		err = tx.Commit(ctx)
	}
	var he *httpErr
	if errors.As(err, &he) {
		httpx.Error(w, he.status, he.msg)
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"id": id, "decision": in.Decision, "status": in.Decision})
}

func noRows(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	return err
}

// ModerateShop: POST /api/admin/shops/{id}/moderate {"decision":"approved|rejected","reason":"...","version":1}
func (h *Handler) ModerateShop(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, []string{"approved", "rejected"}, decideShop)
}

// ShopStatus: PATCH /api/admin/shops/{id}/status {"status":"approved|rejected|blocked","reason":"..."}
func (h *Handler) ShopStatus(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, []string{"approved", "rejected", "blocked"}, decideShop)
}

func decideShop(ctx context.Context, tx pgx.Tx, id, moderator int64, in decisionInput) error {
	var status, name, email string
	var version int
	var changes json.RawMessage
	err := tx.QueryRow(ctx, `SELECT s.status, s.name, s.content_version, s.pending_changes, u.email
		FROM shops s JOIN users u ON u.id = s.owner_id WHERE s.id = $1 FOR UPDATE OF s`, id).
		Scan(&status, &name, &version, &changes, &email)
	if err != nil {
		return noRows(err)
	}
	if in.Version != nil && *in.Version != version {
		return errChanged
	}
	record := in.Decision
	switch {
	case in.Decision == "approved":
		// Одобрение публикует и правки, ожидавшие проверки.
		_, err = tx.Exec(ctx, `UPDATE shops SET status = 'approved', pending_changes = NULL, changes_reason = '',
			name = COALESCE($2::jsonb->>'name', name),
			logo_url = COALESCE($2::jsonb->>'logo_url', logo_url),
			hero_image_url = COALESCE($2::jsonb->>'hero_image_url', hero_image_url),
			footer_image_url = COALESCE($2::jsonb->>'footer_image_url', footer_image_url),
			description = COALESCE($2::jsonb->>'description', description),
			contacts = COALESCE($2::jsonb->>'contacts', contacts),
			phone = COALESCE($2::jsonb->>'phone', phone),
			email = COALESCE($2::jsonb->>'email', email),
			address = COALESCE($2::jsonb->>'address', address)
			WHERE id = $1`, id, changes)
	case in.Decision == "rejected" && status == "approved" && changes != nil:
		// Отклоняем только правки: магазин продолжает работать в прежнем виде.
		record = "changes_rejected"
		_, err = tx.Exec(ctx, "UPDATE shops SET pending_changes = NULL, changes_reason = $2 WHERE id = $1", id, in.Reason)
	default:
		_, err = tx.Exec(ctx, "UPDATE shops SET status = $2 WHERE id = $1", id, in.Decision)
	}
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO moderation_records (shop_id, moderator_id, decision, reason) VALUES ($1, $2, $3, $4)",
		id, moderator, record, in.Reason); err != nil {
		return err
	}
	title := map[string]string{"approved": "Магазин «%s» одобрен", "rejected": "Магазин «%s» не прошёл проверку",
		"blocked": "Магазин «%s» заблокирован", "changes_rejected": "Изменения магазина «%s» отклонены"}[record]
	if err = notify.Push(ctx, tx, id, "moderation", fmt.Sprintf(title, name), in.Reason, "/seller"); err != nil {
		return err
	}
	subject, body := notify.ShopModerated(name, record, in.Reason)
	return notify.Enqueue(ctx, tx, email, subject, body)
}

// ModerateProduct: POST /api/admin/products/{id}/moderate {"decision":"published|rejected","reason":"...","version":1}
func (h *Handler) ModerateProduct(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, []string{"published", "rejected"}, decideProduct)
}

func decideProduct(ctx context.Context, tx pgx.Tx, id, moderator int64, in decisionInput) error {
	var status, name, email string
	var version int
	var shopID int64
	err := tx.QueryRow(ctx, `SELECT p.status, p.name, p.content_version, u.email, p.shop_id
		FROM products p JOIN shops s ON s.id = p.shop_id JOIN users u ON u.id = s.owner_id
		WHERE p.id = $1 AND p.deleted_at IS NULL FOR UPDATE OF p`, id).Scan(&status, &name, &version, &email, &shopID)
	if err != nil {
		return noRows(err)
	}
	if status == "draft" {
		return errDraft
	}
	if in.Version != nil && *in.Version != version {
		return errChanged
	}
	if _, err = tx.Exec(ctx, "UPDATE products SET status = $2, updated_at = now() WHERE id = $1", id, in.Decision); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO moderation_records (product_id, moderator_id, decision, reason) VALUES ($1, $2, $3, $4)",
		id, moderator, in.Decision, in.Reason); err != nil {
		return err
	}
	if err = pushDecision(ctx, tx, shopID, "Товар «"+name+"» ", "опубликован", "отклонён", in, "/seller/products"); err != nil || in.Decision != "rejected" {
		return err
	}
	subject, body := notify.ContentRejected("Товар", name, in.Reason, "/seller/products")
	return notify.Enqueue(ctx, tx, email, subject, body)
}

// pushDecision сообщает продавцу в кабинет об одобрении или отказе.
func pushDecision(ctx context.Context, tx pgx.Tx, shopID int64, what, yes, no string, in decisionInput, link string) error {
	title, reason := what+yes, ""
	if in.Decision == "rejected" {
		title, reason = what+no, in.Reason
	}
	return notify.Push(ctx, tx, shopID, "moderation", title, reason, link)
}

// ModerateReview: PATCH /api/admin/reviews/{id} {"status":"published|rejected","reason":"...","version":1}
func (h *Handler) ModerateReview(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, []string{"published", "rejected"}, decideReview)
}

func decideReview(ctx context.Context, tx pgx.Tx, id, moderator int64, in decisionInput) error {
	var version int
	if err := tx.QueryRow(ctx, "SELECT content_version FROM reviews WHERE id = $1 FOR UPDATE", id).Scan(&version); err != nil {
		return noRows(err)
	}
	if in.Version != nil && *in.Version != version {
		return errChanged
	}
	if _, err := tx.Exec(ctx, "UPDATE reviews SET status = $2, reason = $3 WHERE id = $1", id, in.Decision, in.Reason); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO moderation_records (review_id, moderator_id, decision, reason) VALUES ($1, $2, $3, $4)",
		id, moderator, in.Decision, in.Reason)
	return err
}

// ModerateCollection: PATCH /api/admin/collections/{id} {"status":"published|rejected","reason":"...","version":1}
func (h *Handler) ModerateCollection(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, []string{"published", "rejected"}, func(ctx context.Context, tx pgx.Tx, id, moderator int64, in decisionInput) error {
		var version int
		var name, email string
		var shopID int64
		if err := tx.QueryRow(ctx, `SELECT c.content_version, c.name, u.email, c.shop_id FROM shop_collections c
			JOIN shops s ON s.id = c.shop_id JOIN users u ON u.id = s.owner_id WHERE c.id = $1 FOR UPDATE OF c`, id).
			Scan(&version, &name, &email, &shopID); err != nil {
			return noRows(err)
		}
		if in.Version != nil && *in.Version != version {
			return errChanged
		}
		if _, err := tx.Exec(ctx, "UPDATE shop_collections SET status = $2, reason = $3 WHERE id = $1", id, in.Decision, in.Reason); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO moderation_records (collection_id, moderator_id, decision, reason) VALUES ($1, $2, $3, $4)",
			id, moderator, in.Decision, in.Reason); err != nil {
			return err
		}
		if err := pushDecision(ctx, tx, shopID, "Подборка «"+name+"» ", "опубликована", "отклонена", in, "/seller/promotions"); err != nil || in.Decision != "rejected" {
			return err
		}
		subject, body := notify.ContentRejected("Подборка", name, in.Reason, "/seller/promotions")
		return notify.Enqueue(ctx, tx, email, subject, body)
	})
}

// Collections: GET /api/admin/collections?status=pending
func (h *Handler) Collections(w http.ResponseWriter, r *http.Request) {
	limit, offset := httpx.Paging(r)
	h.list(w, r, `SELECT to_jsonb(c)||jsonb_build_object('shop_name',s.name,'products_count',
		(SELECT count(*) FROM shop_collection_items i WHERE i.collection_id=c.id))
		FROM shop_collections c JOIN shops s ON s.id=c.shop_id
		WHERE ($1='' OR c.status=$1) ORDER BY c.status='pending' DESC, c.id DESC LIMIT $2 OFFSET $3`,
		r.URL.Query().Get("status"), limit, offset)
}
