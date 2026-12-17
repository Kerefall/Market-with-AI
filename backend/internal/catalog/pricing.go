package catalog

import "context"

// publicPrices подставляет текущую акционную цену, сохраняя исходную для отображения.
func (h *Handler) publicPrices(ctx context.Context, items []*Product) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, len(items))
	index := map[int64]*Product{}
	for i, p := range items {
		ids[i] = p.ID
		index[p.ID] = p
	}
	rows, err := h.pool.Query(ctx, `SELECT p.id,p.price::float8,effective_product_price(p.id,p.price,now())::float8,effective_product_variants(p.id,p.variant_rows,now()) FROM products p WHERE p.id=ANY($1)`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var base, price float64
		var variants []Variant
		if err = rows.Scan(&id, &base, &price, &variants); err != nil {
			return err
		}
		p := index[id]
		p.Price = price
		p.VariantRows = variants
		if price < base {
			p.OriginalPrice = base
		}
	}
	return rows.Err()
}
