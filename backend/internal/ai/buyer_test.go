package ai

import (
	"strings"
	"testing"
)

func TestParseBudget(t *testing.T) {
	for text, want := range map[string][2]float64{
		"подарок до 1 500 ₽":             {0, 1500},
		"от 500 до 2 тыс":                {500, 2000},
		"от 500 до 2000 для мамы":        {500, 2000},
		"бюджет 1000-2000":               {1000, 2000},
		"не дороже 990 руб.":             {0, 990},
		"дороже 3000":                    {3000, 0},
		"1000 рублей":                    {0, 1000},
		"лейка на 5 литров":              {0, 0},
		"секатор до 21 см":               {0, 0},
		"повербанк от 10000 мач":         {0, 0},
		"подарок на 8 марта":             {0, 0},
		"наушники":                       {0, 0},
		"лейка 5 литров, не дороже 500р": {0, 500},
	} {
		if low, high := parseBudget(text); low != want[0] || high != want[1] {
			t.Errorf("%q: %v–%v, ожидалось %v", text, low, high, want)
		}
	}
}

func TestParseBuyer(t *testing.T) {
	q := parseBuyer([]buyerMessage{{"user", "Помоги выбрать наушники до 5000"}, {"assistant", "Вот наушники"}, {"user", "а подешевле?"}})
	if q.words != "" || q.allWords != "наушники" || q.max != 5000 || !q.cheapFirst {
		t.Fatalf("уточнение должно помнить диалог: %+v", q)
	}
	q = parseBuyer([]buyerMessage{{"user", "Сравни https://shop.test/catalog/12 и /catalog/7?shop=1"}})
	if len(q.links) != 2 || q.links[0] != 12 || q.links[1] != 7 || q.max != 0 {
		t.Fatalf("ссылки: %+v", q)
	}
}

func TestParseBuyerReply(t *testing.T) {
	found := []buyerProduct{{ID: 7, Name: "Плед флисовый", Price: 1490, OriginalPrice: 1990}, {ID: 12, Name: "Лампа", Price: 890.5}}
	ask := []buyerMessage{{"user", "что-нибудь тёплое до 2000 ₽"}}
	r, err := parseBuyerReply("Плед мягкий, стоит **1 490 ₽**, это меньше 2000 ₽.\n\n**ТОВАРЫ:** 7, 999, 7", ask, found)
	if err != nil || len(r.Products) != 1 || r.Products[0].ID != 7 || strings.Contains(r.Text, "ТОВАРЫ") || strings.Contains(r.Text, "*") {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err = parseBuyerReply("Возьмите плед флисовый.", ask, found); err != nil || len(r.Products) != 1 {
		t.Fatalf("товар из текста: %+v %v", r, err)
	}
	if r, err = parseBuyerReply("Для кого подарок?\nТОВАРЫ: нет", ask, found); err != nil || len(r.Products) != 0 {
		t.Fatalf("без товаров: %+v %v", r, err)
	}
	if _, err = parseBuyerReply("Плед всего за 990 ₽!\nТОВАРЫ: 7", ask, found); err == nil {
		t.Fatal("выдуманная цена должна отклоняться")
	}
	if _, err = parseBuyerReply("ТОВАРЫ: 7", ask, found); err == nil {
		t.Fatal("пустой текст должен отклоняться")
	}
}

func TestRubles(t *testing.T) {
	for v, want := range map[float64]string{450: "450 ₽", 1490: "1 490 ₽", 1234567.5: "1 234 567,5 ₽"} {
		if got := priceText(v); got != want {
			t.Errorf("%v: %q", v, got)
		}
	}
}
