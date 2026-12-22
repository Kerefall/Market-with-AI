package notify

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"shopai/internal/auth"
	"shopai/internal/httpx"
)

// Push кладёт уведомление в кабинет владельца магазина.
func Push(ctx context.Context, db DB, shopID int64, kind, title, body, link string) error {
	_, err := db.Exec(ctx, `INSERT INTO notifications (user_id, shop_id, kind, title, body, link)
		SELECT owner_id, id, $2, $3, $4, $5 FROM shops WHERE id = $1`, shopID, kind, oneLine(dbText(title)), dbText(body), link)
	return err
}

type Inbox struct{ pool *pgxpool.Pool }

func NewInbox(pool *pgxpool.Pool) *Inbox { return &Inbox{pool: pool} }

type inboxItem struct {
	ID        int64     `json:"id"`
	ShopID    *int64    `json:"shop_id"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Link      string    `json:"link"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"created_at"`
}

// List: GET /api/seller/notifications — уведомления по всем магазинам продавца, новые сверху.
func (i *Inbox) List(w http.ResponseWriter, r *http.Request) {
	limit, offset := httpx.Paging(r)
	uid := auth.FromContext(r.Context()).UserID
	rows, err := i.pool.Query(r.Context(), `SELECT id, shop_id, kind, title, body, link, read_at IS NOT NULL, created_at
		FROM notifications WHERE user_id = $1 ORDER BY id DESC LIMIT $2 OFFSET $3`, uid, limit, offset)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[inboxItem])
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	var unread int
	if err = i.pool.QueryRow(r.Context(), "SELECT count(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL", uid).Scan(&unread); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "unread": unread})
}

// Read: POST /api/seller/notifications/read {"up_to":15} — отмечает прочитанными показанные уведомления.
// Пришедшие позже остаются новыми.
func (i *Inbox) Read(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UpTo int64 `json:"up_to"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if _, err := i.pool.Exec(r.Context(), "UPDATE notifications SET read_at = now() WHERE user_id = $1 AND id <= $2 AND read_at IS NULL",
		auth.FromContext(r.Context()).UserID, in.UpTo); err != nil {
		httpx.Internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
