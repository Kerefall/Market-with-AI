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

func TestNeedsReview(t *testing.T) {
	s := func(v string) *string { return &v }
	price := 10.0
	images := []string{"/a.jpg", "/b.jpg"}
	for name, tc := range map[string]struct {
		in   productInput
		want bool
	}{
		"только цена":              {productInput{Price: &price}, false},
		"форма без изменений":      {productInput{Name: s("Лейка"), Description: s("Описание"), Images: &images, Price: &price}, false},
		"другой порядок фото":      {productInput{Images: &[]string{"/b.jpg", "/a.jpg"}}, false},
		"крайние пробелы":          {productInput{Description: s(" Описание\n")}, false},
		"новое название":           {productInput{Name: s("Телефон")}, true},
		"новое описание":           {productInput{Description: s("Другое")}, true},
		"заменили фото":            {productInput{Images: &[]string{"/a.jpg", "/c.jpg"}}, true},
		"удалили фото":             {productInput{Images: &[]string{"/a.jpg"}}, true},
		"одно фото вместо другого": {productInput{Images: &[]string{"/a.jpg", "/a.jpg"}}, true},
	} {
		if got := tc.in.needsReview("Лейка", "Описание", images); got != tc.want {
			t.Errorf("%s: %v, ожидалось %v", name, got, tc.want)
		}
	}
}
