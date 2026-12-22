package admin

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestTextFlags(t *testing.T) {
	for text, want := range map[string][]string{
		"Керамическая кружка 350 мл, 8 цветов":      {},
		"Артикул 4601234567890, размер 80-100-120":  {},
		"Героиня книги, бляха для ремня, суккулент": {},
		"Сталь 1.5 мм. Российский бренд":            {},
		"Звоните: 8 (900) 123-45-67":                {"phone"},
		"+79001234567":                              {"phone"},
		"Пишите на shop@mail.ru":                    {"email"},
		"Дешевле на myshop.ru!":                     {"link"},
		"https://example.test/x":                    {"link"},
		"Пишите в Телеграм @seller_msk":             {"messenger"},
		"Электронные сигареты, вейпы":               {"prohibited"},
		"Мудак продавец, WhatsApp 8-900-123-45-67":  {"phone", "messenger", "obscene"},
	} {
		if got := textFlags(text); !slices.Equal(got, want) {
			t.Errorf("%q: %v вместо %v", text, got, want)
		}
	}
}

func TestWithFlagsLooksOnlyAtPublicText(t *testing.T) {
	for item, want := range map[string]string{
		`{"name":"Магазин","phone":"+79001234567","contacts":"a@b.ru","pending_changes":null}`: `[]`,
		`{"name":"Магазин","pending_changes":{"description":"Ссылка www.x.ru"}}`:               `["link"]`,
		`{"name":"Товар","attributes":[{"name":"Заказ","value":"8 900 123 45 67"}]}`:           `["phone"]`,
	} {
		out, err := withFlags(json.RawMessage(item))
		var got map[string]json.RawMessage
		if err != nil || json.Unmarshal(out, &got) != nil || string(got["flags"]) != want {
			t.Errorf("%s: %s, %v", item, out, err)
		}
	}
}
