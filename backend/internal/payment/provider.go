package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"shopai/internal/httpx"
)

var errProvider = errors.New("payment provider unavailable")

type transaction struct {
	ID        int64   `json:"TransactionId"`
	PublicID  string  `json:"PublicId"`
	InvoiceID string  `json:"InvoiceId"`
	Amount    float64 `json:"Amount"`
	Currency  string  `json:"Currency"`
	Status    string  `json:"Status"`
	Type      int     `json:"Type"`
	Refunded  bool    `json:"Refunded"`
}

func (h *Handler) lookup(ctx context.Context, number string, id int64) (*transaction, error) {
	method := "find"
	payload := map[string]any{"InvoiceId": number}
	if id > 0 {
		method = "get"
		payload = map[string]any{"TransactionId": id}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.apiURL+"/payments/"+method, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(h.publicID, h.secret)
	response, err := h.client.Do(req)
	if err != nil {
		return nil, errProvider
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: HTTP %d", errProvider, response.StatusCode)
	}
	var result struct {
		Success bool         `json:"Success"`
		Model   *transaction `json:"Model"`
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result); err != nil {
		return nil, errProvider
	}
	if !result.Success || result.Model == nil || result.Model.ID <= 0 {
		return nil, nil
	}
	return result.Model, nil
}

func (t *transaction) matches(number, publicID string, total float64) bool {
	return t.ID > 0 && t.PublicID == publicID && t.InvoiceID == number && t.Type == 0 && !t.Refunded && t.Currency == "RUB" && sameAmount(strconv.FormatFloat(t.Amount, 'f', -1, 64), total)
}

// settled: деньги по заказу уже приняты, платить ещё раз нельзя.
func settled(paymentStatus string) bool {
	switch paymentStatus {
	case "paid", "refund_pending", "refunded", "refund_failed":
		return true
	}
	return false
}

// Состояние заказа меняется только по проверенному ответу провайдера или подписанному уведомлению.
func (h *Handler) record(ctx context.Context, o *orderRow, id string, amount float64, success bool) error {
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var paid, status string
	if err = tx.QueryRow(ctx, "SELECT payment_status,status FROM orders WHERE id=$1 FOR UPDATE", o.id).Scan(&paid, &status); err != nil {
		return err
	}
	if !success && settled(paid) {
		return nil
	}
	// Уведомление может прийти повторно: новую оплату отличаем от уже учтённой.
	var known bool
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM payments WHERE provider_tx_id=$1 AND status='success')", id).Scan(&known); err != nil {
		return err
	}
	paymentStatus, orderStatus := "failed", "failed"
	if success {
		paymentStatus, orderStatus = "success", "paid"
	}
	tag, err := tx.Exec(ctx, `INSERT INTO payments(order_id,amount,status,provider,provider_tx_id) VALUES($1,$2,$3,'cloudpayments',$4)
 ON CONFLICT(provider_tx_id) DO UPDATE SET status=EXCLUDED.status,amount=EXCLUDED.amount
 WHERE payments.order_id=EXCLUDED.order_id AND (payments.status<>'success' OR EXCLUDED.status='success')`, o.id, amount, paymentStatus, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("payment transaction does not match order")
	}
	// Позднее подтверждение отменённого заказа запускает возврат вместо восстановления заказа.
	if success && status == "cancelled" {
		if err = QueueRefund(ctx, tx, o.id); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	// Второе списание по уже оплаченному или возвращённому заказу сразу возвращаем покупателю.
	if success && settled(paid) {
		if !known {
			log.Printf("payment: повторная оплата заказа %d (транзакция %s), возврат поставлен в очередь", o.id, id)
			if err = queuePaymentRefund(ctx, tx, o.id, id); err != nil {
				return err
			}
		}
		return tx.Commit(ctx)
	}
	if _, err = tx.Exec(ctx, "UPDATE orders SET payment_status=$2 WHERE id=$1", o.id, orderStatus); err != nil {
		return err
	}
	if success {
		if err = h.paid(ctx, tx, o.id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// OnPaid вызывается в транзакции, когда заказ впервые становится оплаченным (уведомления).
func (h *Handler) OnPaid(fn func(ctx context.Context, tx pgx.Tx, orderID int64) error) { h.onPaid = fn }

func (h *Handler) paid(ctx context.Context, tx pgx.Tx, orderID int64) error {
	if h.onPaid == nil {
		return nil
	}
	return h.onPaid(ctx, tx, orderID)
}

func (h *Handler) sync(ctx context.Context, number string, o *orderRow, id int64) (string, error) {
	t, err := h.lookup(ctx, number, id)
	if err != nil {
		return "", err
	}
	if t == nil {
		return o.payStatus, nil
	}
	if !t.matches(number, h.publicID, o.total) || (id > 0 && id != t.ID) {
		return "", errors.New("payment transaction does not match order")
	}
	switch t.Status {
	case "Completed":
		if err = h.record(ctx, o, strconv.FormatInt(t.ID, 10), t.Amount, true); err != nil {
			return "", err
		}
		var current string
		err = h.pool.QueryRow(ctx, "SELECT payment_status FROM orders WHERE id=$1", o.id).Scan(&current)
		return current, err
	case "Declined", "Cancelled":
		if err = h.record(ctx, o, strconv.FormatInt(t.ID, 10), t.Amount, false); err != nil {
			return "", err
		}
		var status string
		err = h.pool.QueryRow(ctx, "SELECT payment_status FROM orders WHERE id=$1", o.id).Scan(&status)
		return status, err
	default:
		return o.payStatus, nil
	}
}

func (h *Handler) Config(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, 200, map[string]any{"provider": "cloudpayments", "enabled": h.enabled(), "demo": h.publicDemo})
}

// Verify сверяет транзакцию с CloudPayments напрямую, в том числе при локальном запуске без входящих уведомлений.
func (h *Handler) Verify(w http.ResponseWriter, r *http.Request) {
	if !h.enabled() {
		httpx.Error(w, 503, "online payment is not configured")
		return
	}
	var in struct {
		Email         string `json:"email"`
		TransactionID string `json:"transaction_id"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	var id int64
	var err error
	if in.TransactionID != "" {
		id, err = strconv.ParseInt(in.TransactionID, 10, 64)
		if err != nil || id < 1 {
			httpx.Error(w, 400, "invalid transaction id")
			return
		}
	}
	number := chi.URLParam(r, "number")
	var o orderRow
	err = h.pool.QueryRow(r.Context(), "SELECT id,total_amount::float8,status,payment_status FROM orders WHERE number=$1 AND lower(customer_email)=lower($2)", number, strings.TrimSpace(in.Email)).Scan(&o.id, &o.total, &o.status, &o.payStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, 404, "order not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if settled(o.payStatus) {
		httpx.JSON(w, 200, map[string]string{"payment_status": o.payStatus})
		return
	}
	status, err := h.sync(r.Context(), number, &o, id)
	if err != nil {
		if errors.Is(err, errProvider) {
			httpx.Error(w, 502, "payment provider unavailable")
		} else {
			httpx.Error(w, 409, "payment verification failed")
		}
		return
	}
	httpx.JSON(w, 200, map[string]string{"payment_status": status})
}
