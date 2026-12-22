package order

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"shopai/internal/catalog"
	"shopai/internal/notify"
	"shopai/internal/promotion"
)

// ExpireUnpaid отменяет новые заказы, не оплаченные дольше timeout, и возвращает зарезервированный товар.
// Каждый заказ отменяется в своей транзакции; FOR UPDATE SKIP LOCKED позволяет запускать
// задачу на нескольких экземплярах API и не мешает одновременной оплате или смене статуса продавцом.
// Оплата после отмены невозможна: на уведомление Check от CloudPayments для отменённого заказа API отвечает отказом.
func ExpireUnpaid(ctx context.Context, pool *pgxpool.Pool, timeout time.Duration) (int, error) {
	n := 0
	var failed []int64
	var errs error
	for {
		id, err := expireOne(ctx, pool, timeout, failed)
		if err != nil {
			errs = errors.Join(errs, err)
			// Ошибка в одном заказе не должна останавливать отмену остальных.
			if id == 0 || ctx.Err() != nil {
				return n, errs
			}
			log.Printf("orders: автоотмена заказа %d: %v", id, err)
			failed = append(failed, id)
			continue
		}
		if id == 0 {
			return n, errs
		}
		n++
	}
}

// expireOne отменяет один заказ и возвращает его id; 0 — подходящих заказов нет. skip — заказы, которые уже не удалось отменить.
func expireOne(ctx context.Context, pool *pgxpool.Pool, timeout time.Duration, skip []int64) (int64, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var id, shopID int64
	var number string
	// Отменяем только заказы с записью о резерве (её делает оформление, см. create): иначе возврат
	// добавил бы на склад товар, который не списывался, например у заказов из демо-данных.
	err = tx.QueryRow(ctx, `SELECT o.id, o.shop_id, o.number FROM orders o
		WHERE o.status = 'new' AND o.payment_status <> 'paid' AND o.total_amount > 0
		  AND o.created_at < now() - make_interval(secs => $1)
		  AND EXISTS (SELECT 1 FROM stock_movements m
		              WHERE m.kind = 'reserve' AND m.shop_id = o.shop_id AND m.note = 'Заказ ' || o.number)
		  AND NOT (o.id = ANY(COALESCE($2::bigint[], '{}')))
		ORDER BY o.created_at
		LIMIT 1
		FOR UPDATE OF o SKIP LOCKED`, timeout.Seconds(), skip).Scan(&id, &shopID, &number)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	if _, err = tx.Exec(ctx, "UPDATE orders SET status = 'cancelled' WHERE id = $1", id); err != nil {
		return id, err
	}
	if err = releaseOrder(ctx, tx, id, "Автоотмена: заказ "+number+" не оплачен"); err != nil {
		return id, err
	}
	// changed_by = NULL: статус сменила система, а не продавец.
	if _, err = tx.Exec(ctx, "INSERT INTO order_status_history (order_id, status) VALUES ($1, 'cancelled')", id); err != nil {
		return id, err
	}
	var buyerEmail string
	if err = tx.QueryRow(ctx, "SELECT customer_email FROM orders WHERE id = $1", id).Scan(&buyerEmail); err != nil {
		return id, err
	}
	subject, body := notify.OrderExpiredBuyer(number)
	if err = notify.Enqueue(ctx, tx, buyerEmail, subject, body); err != nil {
		return id, err
	}
	if err = notifySeller(ctx, tx, shopID, "order", func() (string, string) { return notify.OrderExpiredSeller(number) }); err != nil {
		return id, err
	}
	if err = tx.Commit(ctx); err != nil {
		return id, err
	}
	log.Printf("orders: заказ %s отменён автоматически, не оплачен за %s", number, timeout)
	return id, nil
}

// releaseOrder возвращает зарезервированный товар и использование промокода отменённого заказа.
// Без записи о резерве (демо-данные) товар со склада не списывался, и возвращать нечего.
func releaseOrder(ctx context.Context, tx pgx.Tx, id int64, note string) error {
	var reserved bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM orders o JOIN stock_movements m
		ON m.kind = 'reserve' AND m.shop_id = o.shop_id AND m.note = 'Заказ ' || o.number WHERE o.id = $1)`, id).Scan(&reserved); err != nil {
		return err
	}
	if reserved {
		if err := catalog.RestoreOrderStock(ctx, tx, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO stock_movements (shop_id, product_id, delta, kind, note)
			SELECT o.shop_id, oi.product_id, oi.quantity, 'return', $2
			FROM order_items oi JOIN orders o ON o.id = oi.order_id WHERE o.id = $1`, id, note); err != nil {
			return err
		}
	}
	return promotion.Release(ctx, tx, id)
}

// RunExpiry раз в every вызывает ExpireUnpaid, пока не отменён ctx.
func RunExpiry(ctx context.Context, pool *pgxpool.Pool, timeout, every time.Duration) {
	log.Printf("orders: автоотмена неоплаченных заказов через %s", timeout)
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if _, err := ExpireUnpaid(ctx, pool, timeout); err != nil && ctx.Err() == nil {
			log.Printf("orders: автоотмена: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
