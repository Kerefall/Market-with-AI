package payment

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"shopai/internal/httpx"
)

// Демонстрация включается явно на учебном стенде и отключается при наличии ключей собственного терминала.
func (h *Handler) EnablePublicDemo(enabled bool) { h.publicDemo = enabled && !h.enabled() }
func (h *Handler) PublicDemoEnabled() bool       { return h.publicDemo }

func (h *Handler) DemoIntent(w http.ResponseWriter, r *http.Request) {
	if !h.publicDemo {
		httpx.Error(w, 404, "not found")
		return
	}
	var total float64
	var status, paid string
	err := h.pool.QueryRow(r.Context(), "SELECT total_amount::float8,status,payment_status FROM orders WHERE number=$1 AND lower(customer_email)=lower($2)", chi.URLParam(r, "number"), strings.TrimSpace(r.URL.Query().Get("email"))).Scan(&total, &status, &paid)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, 404, "order not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if status == "cancelled" {
		httpx.Error(w, 409, "order is cancelled")
		return
	}
	if settled(paid) {
		httpx.Error(w, 409, "order is already paid")
		return
	}
	if total <= 0 {
		httpx.Error(w, 409, "payment is not required for this order")
		return
	}
	httpx.JSON(w, 200, map[string]any{"publicTerminalId": "test_api_00000000000000000000002", "paymentSchema": "Single", "description": "Оплата заказа", "amount": total, "currency": "RUB", "culture": "ru-RU", "skin": "modern", "emailBehavior": "Hidden", "tokenize": false, "retryPayment": false, "restrictedPaymentMethods": []string{"TcsInstallment", "Sbp", "TinkoffPay", "MirPay", "Dolyame", "ForeignCard", "SberPay"}})
}

// Публичный виджет не предоставляет серверную проверку транзакции. Этот метод сохраняет только демонстрационную операцию.
// В рабочем режиме маршрут отсутствует; реальные платежи подтверждаются через API и подписанные уведомления.
func (h *Handler) DemoComplete(w http.ResponseWriter, r *http.Request) {
	if !h.publicDemo {
		httpx.Error(w, 404, "not found")
		return
	}
	var in struct {
		Email         string `json:"email"`
		TransactionID string `json:"transaction_id"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	id, err := strconv.ParseInt(in.TransactionID, 10, 64)
	if err != nil || id <= 0 {
		httpx.Error(w, 400, "invalid transaction id")
		return
	}
	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var o orderRow
	err = tx.QueryRow(ctx, "SELECT id,total_amount::float8,status,payment_status FROM orders WHERE number=$1 AND lower(customer_email)=lower($2) FOR UPDATE", chi.URLParam(r, "number"), strings.TrimSpace(in.Email)).Scan(&o.id, &o.total, &o.status, &o.payStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, 404, "order not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if o.status == "cancelled" {
		httpx.Error(w, 409, "order is cancelled")
		return
	}
	if o.payStatus == "paid" {
		httpx.JSON(w, 200, map[string]string{"payment_status": "paid"})
		return
	}
	if settled(o.payStatus) {
		httpx.Error(w, 409, "order is already paid")
		return
	}
	if o.total <= 0 {
		httpx.Error(w, 409, "payment is not required for this order")
		return
	}
	tag, err := tx.Exec(ctx, `INSERT INTO payments(order_id,amount,status,provider,provider_tx_id) VALUES($1,$2,'success','cloudpayments_demo',$3)
 ON CONFLICT(provider_tx_id) DO NOTHING`, o.id, o.total, strconv.FormatInt(id, 10))
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if tag.RowsAffected() != 1 {
		httpx.Error(w, 409, "payment verification failed")
		return
	}
	if _, err = tx.Exec(ctx, "UPDATE orders SET payment_status='paid' WHERE id=$1", o.id); err != nil {
		httpx.Internal(w, err)
		return
	}
	if err = h.paid(ctx, tx, o.id); err != nil {
		httpx.Internal(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, map[string]string{"payment_status": "paid"})
}
