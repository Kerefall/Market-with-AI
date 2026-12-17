package order

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"shopai/internal/auth"
	"shopai/internal/catalog"
	"shopai/internal/httpx"
	"shopai/internal/notify"
)

func (h *Handler) Mine(w http.ResponseWriter, r *http.Request) {
	limit, offset := httpx.Paging(r)
	rows, err := h.pool.Query(r.Context(), "SELECT "+cols+" FROM orders WHERE buyer_id=$1 ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3", auth.FromContext(r.Context()).UserID, limit, offset)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	items := []*Order{}
	for rows.Next() {
		o, e := scanOrder(rows)
		if e != nil {
			rows.Close()
			httpx.Internal(w, e)
			return
		}
		items = append(items, o)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	for _, o := range items {
		if err = h.loadDetails(r.Context(), o); err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	httpx.JSON(w, 200, map[string]any{"items": items})
}

func (h *Handler) CancelMine(w http.ResponseWriter, r *http.Request) {
	user := auth.FromContext(r.Context()).UserID
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	var id, shopID int64
	var status, paid string
	err = tx.QueryRow(r.Context(), "SELECT id,shop_id,status,payment_status FROM orders WHERE number=$1 AND buyer_id=$2 FOR UPDATE", chi.URLParam(r, "number"), user).Scan(&id, &shopID, &status, &paid)
	if err != nil {
		httpx.Error(w, 404, "order not found")
		return
	}
	if (status != "new" && status != "assembling") || (paid == "paid" || paid == "refund_pending" || paid == "refunded" || paid == "refund_failed") {
		httpx.Error(w, 409, "order cannot be cancelled")
		return
	}
	_, err = tx.Exec(r.Context(), "UPDATE orders SET status='cancelled' WHERE id=$1", id)
	if err == nil {
		err = catalog.RestoreOrderStock(r.Context(), tx, id)
	}
	if err == nil {
		_, err = tx.Exec(r.Context(), "INSERT INTO stock_movements(shop_id,product_id,delta,kind,note) SELECT $2,product_id,quantity,'return','Отмена заказа покупателем' FROM order_items WHERE order_id=$1", id, shopID)
	}
	if err == nil {
		_, err = tx.Exec(r.Context(), "INSERT INTO order_status_history(order_id,status,changed_by) VALUES($1,'cancelled',$2)", id, user)
	}
	if err == nil {
		number := chi.URLParam(r, "number")
		err = notifySeller(r.Context(), tx, shopID, func() (string, string) { return notify.OrderCancelledByBuyerSeller(number) })
	}
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "cancelled"})
}
