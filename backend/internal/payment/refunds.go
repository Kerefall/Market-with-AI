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
	"time"

	"github.com/jackc/pgx/v5"
	"shopai/internal/httpx"
	"shopai/internal/notify"
)

// QueueRefund вызывается под блокировкой заказа в той же транзакции, что и отмена.
func QueueRefund(ctx context.Context, tx pgx.Tx, orderID int64) error {
	if _, err := tx.Exec(ctx, `INSERT INTO payment_refunds(payment_id,order_id,amount)
	 SELECT id,order_id,amount FROM payments WHERE order_id=$1 AND status='success' AND amount>0
	 ON CONFLICT(payment_id) DO NOTHING`, orderID); err != nil {
		return err
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM payment_refunds WHERE order_id=$1", orderID).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		// Без исходной транзакции нельзя объявлять возврат выполненным.
		_, err := tx.Exec(ctx, "UPDATE orders SET payment_status='refund_failed' WHERE id=$1", orderID)
		if err != nil {
			return err
		}
		return refundNotice(ctx, tx, orderID, "needs_review")
	}
	return updateRefundStatus(ctx, tx, orderID)
}

// queuePaymentRefund возвращает одну лишнюю оплату, не трогая основную.
func queuePaymentRefund(ctx context.Context, tx pgx.Tx, orderID int64, providerTxID string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO payment_refunds(payment_id,order_id,amount)
	 SELECT id,order_id,amount FROM payments WHERE order_id=$1 AND provider_tx_id=$2 AND status='success' AND amount>0
	 ON CONFLICT(payment_id) DO NOTHING`, orderID, providerTxID); err != nil {
		return err
	}
	return updateRefundStatus(ctx, tx, orderID)
}

// updateRefundStatus: пока есть успешная оплата без возврата, заказ остаётся оплаченным.
func updateRefundStatus(ctx context.Context, tx pgx.Tx, orderID int64) error {
	_, err := tx.Exec(ctx, `UPDATE orders SET payment_status=CASE
	 WHEN EXISTS(SELECT 1 FROM payments p WHERE p.order_id=$1 AND p.status='success' AND p.amount>0
	   AND NOT EXISTS(SELECT 1 FROM payment_refunds r WHERE r.payment_id=p.id)) THEN 'paid'
	 WHEN EXISTS(SELECT 1 FROM payment_refunds WHERE order_id=$1 AND status='needs_review') THEN 'refund_failed'
	 WHEN EXISTS(SELECT 1 FROM payment_refunds WHERE order_id=$1 AND status<>'succeeded') THEN 'refund_pending'
	 ELSE 'refunded' END WHERE id=$1`, orderID)
	return err
}

type refundJob struct {
	ID, OrderID                           int64
	Amount                                float64
	Provider, PaymentID, RefundID, Status string
	FirstAttempt                          time.Time
}

// RunRefunds обрабатывает очередь независимо от открытой страницы покупателя.
func (h *Handler) RunRefunds(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		for ctx.Err() == nil {
			processed, err := h.ProcessRefund(ctx)
			if err != nil {
				log.Printf("refund queue: %v", err)
			}
			if err != nil || !processed {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Короткая аренда не держит транзакцию БД во время обращения к провайдеру.
func (h *Handler) ProcessRefund(ctx context.Context) (bool, error) {
	var j refundJob
	err := h.pool.QueryRow(ctx, `WITH claimed AS (
	 UPDATE payment_refunds SET locked_until=now()+interval '1 minute', attempts=attempts+1,
	 first_attempt_at=COALESCE(first_attempt_at,now()) WHERE id=(
	 SELECT id FROM payment_refunds WHERE status IN ('pending','submitted') AND next_attempt_at<=now()
	 AND (locked_until IS NULL OR locked_until<now()) ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 1)
	 RETURNING *) SELECT c.id,c.order_id,c.amount::float8,c.status,c.first_attempt_at,
	 COALESCE(c.provider_refund_id,''),p.provider,COALESCE(p.provider_tx_id,'')
	 FROM claimed c JOIN payments p ON p.id=c.payment_id`).Scan(&j.ID, &j.OrderID, &j.Amount, &j.Status, &j.FirstAttempt, &j.RefundID, &j.Provider, &j.PaymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	status, refundID, message := "pending", j.RefundID, ""
	switch {
	case (j.Provider == "cloudpayments_demo" || j.Provider == "test") && h.publicDemo:
		status = "succeeded"
	case j.Provider != "cloudpayments" || !h.enabled():
		status, message = "needs_review", "Возврат требует проверки: платёжный терминал недоступен."
	case j.Status == "submitted":
		id, _ := strconv.ParseInt(j.RefundID, 10, 64)
		var t *transaction
		t, err = h.lookup(ctx, "", id)
		if err == nil && t != nil && t.ID == id && t.PublicID == h.publicID && t.Currency == "RUB" && sameAmount(strconv.FormatFloat(t.Amount, 'f', -1, 64), j.Amount) {
			switch t.Status {
			case "Completed":
				status = "succeeded"
			case "Declined", "Cancelled":
				status, message = "needs_review", "Платёжный сервис отклонил возврат. Проверьте транзакцию в CloudPayments."
			default:
				status = "submitted"
			}
		} else {
			status = "submitted"
		}
		// Сначала спрашиваем статус и только потом сдаёмся: обработчик мог долго не запускаться.
		if status == "submitted" && time.Since(j.FirstAttempt) > 24*time.Hour {
			status, message, err = "needs_review", "Платёжный сервис не подтвердил возврат. Проверьте транзакцию в CloudPayments.", nil
		}
	default:
		// Кэш X-Request-ID у провайдера хранится час. Позже возврат повторяем, только если
		// провайдер подтверждает, что исходный платёж ещё не возвращён.
		send := true
		if time.Since(j.FirstAttempt) > 45*time.Minute {
			id, _ := strconv.ParseInt(j.PaymentID, 10, 64)
			var t *transaction
			t, err = h.lookup(ctx, "", id)
			known := err == nil && t != nil && t.ID == id && t.PublicID == h.publicID
			switch {
			case known && t.Refunded:
				status, send = "succeeded", false
			case known && t.Status == "Completed" && time.Since(j.FirstAttempt) <= 24*time.Hour:
			case err != nil && time.Since(j.FirstAttempt) <= 24*time.Hour:
				send = false
			default:
				status, message, send, err = "needs_review", "Не удалось подтвердить возврат. Проверьте транзакцию в CloudPayments.", false, nil
			}
		}
		if send {
			var rejected bool
			refundID, rejected, err = h.requestRefund(ctx, j)
			if rejected {
				status, message = "needs_review", "Платёжный сервис отклонил возврат. Проверьте транзакцию в CloudPayments."
			} else if err == nil {
				status = "submitted"
			}
		}
	}
	if err != nil {
		message = "Ожидаем ответ платёжного сервиса."
	}
	return true, h.finishRefund(ctx, j, status, refundID, message)
}

func (h *Handler) requestRefund(ctx context.Context, j refundJob) (string, bool, error) {
	id, err := strconv.ParseInt(j.PaymentID, 10, 64)
	if err != nil || id <= 0 {
		return "", true, nil
	}
	raw, _ := json.Marshal(map[string]any{"TransactionId": id, "Amount": j.Amount})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.apiURL+"/payments/refund", bytes.NewReader(raw))
	if err != nil {
		return "", false, err
	}
	req.SetBasicAuth(h.publicID, h.secret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-ID", "market-full-refund-"+j.PaymentID)
	res, err := h.client.Do(req)
	if err != nil {
		return "", false, errProvider
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", false, errProvider
	}
	var result struct {
		Success bool
		Model   *struct {
			TransactionID int64 `json:"TransactionId"`
		}
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result); err != nil {
		return "", false, errProvider
	}
	if !result.Success {
		return "", true, nil
	}
	if result.Model == nil || result.Model.TransactionID <= 0 {
		return "", false, errProvider
	}
	return strconv.FormatInt(result.Model.TransactionID, 10), false, nil
}

func (h *Handler) finishRefund(ctx context.Context, j refundJob, status, id, message string) error {
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT id FROM orders WHERE id=$1 FOR UPDATE", j.OrderID); err != nil {
		return err
	}
	var current string
	if err = tx.QueryRow(ctx, "SELECT status FROM payment_refunds WHERE id=$1 FOR UPDATE", j.ID).Scan(&current); err != nil {
		return err
	}
	// Подписанное уведомление могло завершить возврат раньше HTTP-ответа.
	if current == "succeeded" {
		return nil
	}
	_, err = tx.Exec(ctx, `UPDATE payment_refunds SET status=$2,provider_refund_id=NULLIF($3,''),last_error=$4,
	 locked_until=NULL,next_attempt_at=now()+interval '30 seconds',completed_at=CASE WHEN $2='succeeded' THEN now() END WHERE id=$1`, j.ID, status, id, message)
	if err != nil {
		return err
	}
	if err = updateRefundStatus(ctx, tx, j.OrderID); err != nil {
		return err
	}
	if status == "succeeded" || status == "needs_review" {
		if err = refundNotice(ctx, tx, j.OrderID, status); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func refundNotice(ctx context.Context, tx pgx.Tx, orderID int64, status string) error {
	var number, email string
	var shopID int64
	if err := tx.QueryRow(ctx, "SELECT number,customer_email,shop_id FROM orders WHERE id=$1", orderID).Scan(&number, &email, &shopID); err != nil {
		return err
	}
	if status == "succeeded" {
		return notify.Enqueue(ctx, tx, email, "Возврат по заказу "+number, "Возврат по заказу "+number+" оформлен. Срок зачисления зависит от банка.")
	}
	email, err := notify.SellerEmail(ctx, tx, shopID)
	if err != nil {
		return err
	}
	return notify.Enqueue(ctx, tx, email, "Проверьте возврат по заказу "+number, "Возврат не подтверждён. Проверьте исходную транзакцию в личном кабинете CloudPayments. Повторный возврат автоматически не отправляется.")
}

// Refund принимает только подписанные уведомления с исходной транзакцией и полной суммой.
func (h *Handler) Refund(w http.ResponseWriter, r *http.Request) {
	f, ok := h.verified(w, r)
	if !ok {
		return
	}
	if f["OperationType"] != "" && f["OperationType"] != "Refund" {
		reply(w, codeRejected)
		return
	}
	if f["Status"] != "" && f["Status"] != "Completed" {
		reply(w, codeRejected)
		return
	}
	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var orderID, paymentID int64
	var amount float64
	err = tx.QueryRow(ctx, `SELECT p.order_id,p.id,p.amount::float8 FROM payments p JOIN orders o ON o.id=p.order_id
	 WHERE p.provider='cloudpayments' AND p.provider_tx_id=$1 AND p.status='success' FOR UPDATE OF o`, f["PaymentTransactionId"]).Scan(&orderID, &paymentID, &amount)
	if errors.Is(err, pgx.ErrNoRows) {
		reply(w, codeRejected)
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	id, parseErr := strconv.ParseInt(f["TransactionId"], 10, 64)
	if parseErr != nil || id <= 0 || !sameAmount(f["Amount"], amount) {
		reply(w, codeRejected)
		return
	}
	var previous string
	err = tx.QueryRow(ctx, "SELECT status FROM payment_refunds WHERE payment_id=$1 FOR UPDATE", paymentID).Scan(&previous)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		httpx.Internal(w, err)
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO payment_refunds(payment_id,order_id,amount,status,provider_refund_id,completed_at)
	 VALUES($1,$2,$3,'succeeded',$4,now()) ON CONFLICT(payment_id) DO UPDATE SET status='succeeded',
	 provider_refund_id=EXCLUDED.provider_refund_id,completed_at=now(),locked_until=NULL,last_error=''`, paymentID, orderID, amount, strconv.FormatInt(id, 10))
	if err == nil {
		err = updateRefundStatus(ctx, tx, orderID)
	}
	if err == nil && previous != "succeeded" {
		err = refundNotice(ctx, tx, orderID, "succeeded")
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		httpx.Internal(w, fmt.Errorf("refund notification: %w", err))
		return
	}
	reply(w, codeOK)
}
