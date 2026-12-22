package catalog

import "testing"

func TestProductInputLimits(t *testing.T) {
	price := func(v float64) *productInput { return &productInput{Price: &v} }
	stock := func(v int) *productInput { return &productInput{Stock: &v} }
	for name, tc := range map[string]struct {
		in *productInput
		ok bool
	}{
		"обычная цена":         {price(450), true},
		"отрицательная цена":   {price(-1), false},
		"цена не влезает в БД": {price(1e15), false},
		"обычный остаток":      {stock(40), true},
		"остаток не влезает":   {stock(3_000_000_000), false},
	} {
		if msg := tc.in.validate(); (msg == "") != tc.ok {
			t.Errorf("%s: %q", name, msg)
		}
	}
}
