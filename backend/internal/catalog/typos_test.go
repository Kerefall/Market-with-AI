package catalog

import "testing"

func TestCorrect(t *testing.T) {
	vocabulary := searchWords("Наушники беспроводные Кружка керамическая Плед флисовый Лампа настольная Ваза Чёрный")
	for query, want := range map[string]string{
		"науншики":             "наушники",
		"кружкка":              "кружка",
		"Беспроводые наушники": "беспроводные наушники",
		"ламра настольная":     "лампа настольная",
		"плет":                 "плед",
		"чорный":               "черный",
		"наушники":             "", // знакомое слово не меняем
		"телевизор":            "", // ничего похожего
		"ваз":                  "", // слишком коротко
	} {
		if got := correct(query, vocabulary); got != want {
			t.Errorf("%q: получили %q, нужно %q", query, got, want)
		}
	}
}

func TestDistance(t *testing.T) {
	for _, c := range []struct {
		a, b        string
		limit, want int
	}{{"кот", "кот", 1, 0}, {"кот", "кто", 1, 1}, {"кот", "крот", 1, 1}, {"кот", "слон", 1, 2}, {"кот", "котлован", 2, 3}} {
		if got := distance(c.a, c.b, c.limit); got != c.want {
			t.Errorf("%s/%s: %d вместо %d", c.a, c.b, got, c.want)
		}
	}
}
