package catalog

import (
	"context"
	"encoding/json"
)

// optionalCost различает «поле не прислали» (не менять) и null (себестоимость не указана).
type optionalCost struct {
	Set   bool
	Value *float64
}

func (c *optionalCost) UnmarshalJSON(data []byte) error {
	c.Set = true
	return json.Unmarshal(data, &c.Value)
}

// loadCosts добавляет себестоимость. Вызывается только в кабинете продавца: покупателям её не отдаём,
// поэтому в общий список столбцов productCols она не входит.
func (h *Handler) loadCosts(ctx context.Context, items []*Product) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, len(items))
	index := map[int64]*Product{}
	for i, p := range items {
		ids[i] = p.ID
		index[p.ID] = p
	}
	rows, err := h.pool.Query(ctx, "SELECT id, cost::float8 FROM products WHERE id = ANY($1) AND cost IS NOT NULL", ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var cost float64
		if err = rows.Scan(&id, &cost); err != nil {
			return err
		}
		index[id].Cost = &cost
	}
	return rows.Err()
}
