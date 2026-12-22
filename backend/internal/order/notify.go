package order

import (
	"context"

	"github.com/jackc/pgx/v5"

	"shopai/internal/notify"
)

// notifyCreated ставит в очередь письма о новом заказе покупателю и продавцу (в транзакции оформления).
func notifyCreated(ctx context.Context, db notify.DB, o *Order) error {
	lines := make([]notify.OrderLine, 0, len(o.Items))
	for _, it := range o.Items {
		name := it.ProductName
		if it.VariantLabel != "" {
			name += " (" + it.VariantLabel + ")"
		}
		lines = append(lines, notify.OrderLine{Name: name, Quantity: it.Quantity, Price: it.UnitPrice})
	}
	subject, body := notify.OrderCreatedBuyer(o.Number, o.TotalAmount, lines)
	if err := notify.Enqueue(ctx, db, o.CustomerEmail, subject, body); err != nil {
		return err
	}
	return notifySeller(ctx, db, o.ShopID, "order", func() (string, string) { return notify.OrderCreatedSeller(o.Number, o.TotalAmount, lines) })
}

// NotifyPaid — письмо продавцу об оплате; вызывается платёжным модулем в его транзакции.
func NotifyPaid(ctx context.Context, tx pgx.Tx, orderID int64) error {
	var number string
	var total float64
	var shopID int64
	if err := tx.QueryRow(ctx, "SELECT number, total_amount::float8, shop_id FROM orders WHERE id = $1", orderID).Scan(&number, &total, &shopID); err != nil {
		return err
	}
	return notifySeller(ctx, tx, shopID, "order", func() (string, string) { return notify.OrderPaidSeller(number, total) })
}

// lowStockThreshold — при каком остатке предупреждать продавца (LOW_STOCK_THRESHOLD). 0 — не предупреждать.
var lowStockThreshold = 5

func SetLowStockThreshold(n int) { lowStockThreshold = n }

// notifyLowStock предупреждает продавца, если заказ опустил остаток товара ниже порога.
// Письмо уходит только в момент пересечения порога, а не после каждого следующего заказа.
func notifyLowStock(ctx context.Context, tx pgx.Tx, shopID int64, sold map[int64]int) error {
	if lowStockThreshold <= 0 || len(sold) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(sold))
	for id := range sold {
		ids = append(ids, id)
	}
	rows, err := tx.Query(ctx, "SELECT id, name, stock FROM products WHERE id = ANY($1) ORDER BY id", ids)
	if err != nil {
		return err
	}
	var low []notify.StockLine
	for rows.Next() {
		var id int64
		var l notify.StockLine
		if err := rows.Scan(&id, &l.Name, &l.Stock); err != nil {
			rows.Close()
			return err
		}
		if before := l.Stock + sold[id]; before >= lowStockThreshold && l.Stock < lowStockThreshold {
			low = append(low, l)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(low) == 0 {
		return err
	}
	return notifySeller(ctx, tx, shopID, "stock", func() (string, string) { return notify.LowStockSeller(low) })
}

// notifySeller отправляет продавцу письмо и кладёт короткое уведомление в кабинет. kind — order или stock.
func notifySeller(ctx context.Context, db notify.DB, shopID int64, kind string, msg func() (string, string)) error {
	to, err := notify.SellerEmail(ctx, db, shopID)
	if err != nil {
		return err
	}
	subject, body := msg()
	link := "/seller/orders"
	if kind == "stock" {
		link = "/seller/inventory"
	}
	if err = notify.Push(ctx, db, shopID, kind, subject, "", link); err != nil {
		return err
	}
	return notify.Enqueue(ctx, db, to, subject, body)
}
