package catalog

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"math"
	"regexp"
)

type Variant struct {
	ID    string  `json:"id"`
	Color string  `json:"color"`
	Size  string  `json:"size"`
	SKU   string  `json:"sku"`
	Price float64 `json:"price"`
	Stock int     `json:"stock"`
	// StockWas приходит только от формы продавца (см. mergeStock) и не хранится.
	StockWas *int `json:"stock_was,omitempty"`
}

var variantIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)

func validateVariants(items []Variant) string {
	if len(items) > 100 {
		return "at most 100 variants per product"
	}
	ids := map[string]bool{}
	total := 0
	for _, item := range items {
		if !variantIDPattern.MatchString(item.ID) || ids[item.ID] || item.Stock < 0 || item.Stock > 1000000 || item.Price < 0 || math.IsNaN(item.Price) || math.IsInf(item.Price, 0) || item.Price > 9999999999 || len([]rune(item.Color)) > 100 || len([]rune(item.Size)) > 100 || len(item.SKU) > 100 {
			return "invalid product variant"
		}
		ids[item.ID] = true
		total += item.Stock
	}
	if total > 2147483647 {
		return "invalid stock"
	}
	return ""
}
func VariantTotals(items []Variant) (float64, int) {
	price := 0.0
	stock := 0
	for i, item := range items {
		if i == 0 || item.Price < price {
			price = item.Price
		}
		stock += item.Stock
	}
	return price, stock
}

// Общий остаток и остаток варианта меняются вместе под блокировкой товара.
func AdjustVariantStock(ctx context.Context, tx pgx.Tx, id int64, variantID string, delta int) error {
	var stock int
	var variants []Variant
	err := tx.QueryRow(ctx, "SELECT stock,variant_rows FROM products WHERE id=$1 FOR UPDATE", id).Scan(&stock, &variants)
	if err != nil {
		return err
	}
	if stock+delta < 0 || stock+delta > 2147483647 {
		return errors.New("not enough stock")
	}
	if len(variants) > 0 {
		found := false
		for i := range variants {
			if variants[i].ID == variantID {
				if variants[i].Stock+delta < 0 {
					return errors.New("not enough stock")
				}
				variants[i].Stock += delta
				found = true
				break
			}
		}
		if !found {
			return errors.New("product variant not found")
		}
	}
	if variants == nil {
		variants = []Variant{}
	}
	_, err = tx.Exec(ctx, "UPDATE products SET stock=stock+$2,variant_rows=$3,updated_at=now() WHERE id=$1", id, delta, variants)
	return err
}
func RestoreOrderStock(ctx context.Context, tx pgx.Tx, orderID int64) error {
	rows, err := tx.Query(ctx, "SELECT product_id,variant_id,quantity FROM order_items WHERE order_id=$1 ORDER BY product_id,id", orderID)
	if err != nil {
		return err
	}
	type item struct {
		id       int64
		variant  string
		quantity int
	}
	items := []item{}
	for rows.Next() {
		var it item
		if err = rows.Scan(&it.id, &it.variant, &it.quantity); err != nil {
			break
		}
		items = append(items, it)
	}
	rows.Close()
	if err == nil {
		err = rows.Err()
	}
	if err != nil {
		return err
	}
	for _, it := range items {
		if err = AdjustVariantStock(ctx, tx, it.id, it.variant, it.quantity); err != nil {
			return err
		}
	}
	return nil
}
