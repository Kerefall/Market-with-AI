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
)

// ExpireUnpaid отменяет новые заказы, не оплаченные дольше timeout, и возвращает зарезервированный товар.
// Каждый заказ отменяется в своей транзакции; FOR UPDATE SKIP LOCKED позволяет запускать
// задачу на нескольких экземплярах API и не мешает одновременной оплате или смене статуса продавцом.
// Оплата после отмены невозможна: на уведомление Check от CloudPayments для отменённого заказа API отвечает отказом.
func ExpireUnpaid(ctx context.Context, pool *pgxpool.Pool, timeout time.Duration) (int, error) {
	n := 0
	for {
		done, err := expireOne(ctx, pool, timeout)
		if err != nil || !done {
			return n, err
		}
		n++
	}
}

func expireOne(ctx context.Context, pool *pgxpool.Pool, timeout time.Duration) (bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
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
		ORDER BY o.created_at
		LIMIT 1
		FOR UPDATE OF o SKIP LOCKED`, timeout.Seconds()).Scan(&id, &shopID, &number)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if _, err = tx.Exec(ctx, "UPDATE orders SET status = 'cancelled' WHERE id = $1", id); err != nil {
		return false, err
	}
	if err = catalog.RestoreOrderStock(ctx, tx, id); err != nil {
		return false, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO stock_movements (shop_id, product_id, delta, kind, note)
		SELECT $2, product_id, quantity, 'return', 'Автоотмена: заказ ' || $3 || ' не оплачен'
		FROM order_items WHERE order_id = $1`, id, shopID, number); err != nil {
		return false, err
	}
	// changed_by = NULL: статус сменила система, а не продавец.
	if _, err = tx.Exec(ctx, "INSERT INTO order_status_history (order_id, status) VALUES ($1, 'cancelled')", id); err != nil {
		return false, err
	}
	var buyerEmail string
	if err = tx.QueryRow(ctx, "SELECT customer_email FROM orders WHERE id = $1", id).Scan(&buyerEmail); err != nil {
		return false, err
	}
	subject, body := notify.OrderExpiredBuyer(number)
	if err = notify.Enqueue(ctx, tx, buyerEmail, subject, body); err != nil {
		return false, err
	}
	if err = notifySeller(ctx, tx, shopID, func() (string, string) { return notify.OrderExpiredSeller(number) }); err != nil {
		return false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	log.Printf("orders: заказ %s отменён автоматически, не оплачен за %s", number, timeout)
	return true, nil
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
