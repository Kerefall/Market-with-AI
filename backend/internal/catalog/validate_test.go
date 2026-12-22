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
	category, other := int64(1), int64(2)
	old := content{name: "Лейка", description: "Описание", brand: "Сад", details: "Подробно", tags: "лейка", categoryID: &category, images: images,
		attributes:  []Attribute{{Name: "Цвет", Value: "синий"}},
		variantRows: []Variant{{ID: "1", Color: "синий", Size: "S", SKU: "A", Price: 10, Stock: 5}}}
	for name, tc := range map[string]struct {
		in   productInput
		want bool
	}{
		"только цена":         {productInput{Price: &price}, false},
		"форма без изменений": {productInput{Name: s("Лейка"), Description: s("Описание"), Images: &images, Price: &price}, false},
		"другой порядок фото": {productInput{Images: &[]string{"/b.jpg", "/a.jpg"}}, false},
		"крайние пробелы":     {productInput{Description: s(" Описание\n")}, false},
		"та же характеристика с группой по умолчанию": {productInput{Attributes: &[]Attribute{{Name: "Цвет", Value: "синий", Group: "Обязательные"}}}, false},
		"цена и артикул варианта":                     {productInput{VariantRows: &[]Variant{{ID: "1", Color: "синий", Size: "S", SKU: "B", Price: 20, Stock: 1}}}, false},
		"текст варианта":                              {productInput{VariantRows: &[]Variant{{ID: "1", Color: "пишите в чат", Size: "S", SKU: "A", Price: 10, Stock: 5}}}, true},
		"характеристика":                              {productInput{Attributes: &[]Attribute{{Name: "Цвет", Value: "красный"}}}, true},
		"бренд":                                       {productInput{Brand: s("Другой")}, true},
		"подробное описание":                          {productInput{Details: s("http://example.com")}, true},
		"теги":                                        {productInput{Tags: s("телефон")}, true},
		"категория":                                   {productInput{CategoryID: &other}, true},
		"новое название":                              {productInput{Name: s("Телефон")}, true},
		"новое описание":                              {productInput{Description: s("Другое")}, true},
		"заменили фото":                               {productInput{Images: &[]string{"/a.jpg", "/c.jpg"}}, true},
		"удалили фото":                                {productInput{Images: &[]string{"/a.jpg"}}, true},
		"одно фото вместо другого":                    {productInput{Images: &[]string{"/a.jpg", "/a.jpg"}}, true},
	} {
		if got := tc.in.needsReview(old); got != tc.want {
			t.Errorf("%s: %v, ожидалось %v", name, got, tc.want)
		}
	}
}

func TestMergeStock(t *testing.T) {
	n := func(v int) *int { return &v }
	// Продавец открыл форму при 18 штуках, за это время купили 2, он сохранил только цену.
	in := productInput{Stock: n(18), StockWas: n(18)}
	if msg := in.mergeStock(16, nil); msg != "" || *in.Stock != 16 {
		t.Fatalf("%q %d", msg, *in.Stock)
	}
	in = productInput{Stock: n(28), StockWas: n(18)}
	if in.mergeStock(16, nil); *in.Stock != 26 {
		t.Fatalf("прибавка 10: %d", *in.Stock)
	}
	in = productInput{Stock: n(0), StockWas: n(18)}
	if msg := in.mergeStock(16, nil); msg == "" {
		t.Fatal("отрицательный остаток должен отклоняться")
	}
	rows := []Variant{{ID: "a", Stock: 3, Price: 5}, {ID: "b", Stock: 7, Price: 9}}
	in = productInput{VariantRows: &[]Variant{{ID: "a", Stock: 5, StockWas: n(5), Price: 5}, {ID: "c", Stock: 4, Price: 2}}}
	if msg := in.mergeStock(10, rows); msg != "" || (*in.VariantRows)[0].Stock != 3 || *in.Stock != 7 || *in.Price != 2 {
		t.Fatalf("варианты: %q %+v %d", msg, *in.VariantRows, *in.Stock)
	}
	price := 1.0
	in = productInput{Price: &price, Stock: n(100)}
	if in.mergeStock(10, rows); in.Price != nil || in.Stock != nil {
		t.Fatal("цена и остаток товара с вариантами задаются только вариантами")
	}
}
