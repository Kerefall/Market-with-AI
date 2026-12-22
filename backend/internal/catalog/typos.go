package catalog

import (
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Словарь для исправления опечаток строится по стольким товарам: этого хватает любому магазину.
const vocabularyProducts = 2000

// CorrectQuery исправляет опечатки в поиске по словам из товаров витрины. shopID = 0 — по всем магазинам.
// Возвращает пустую строку, если исправлять нечего. Вызывается, только когда обычный поиск ничего не нашёл.
func CorrectQuery(ctx context.Context, pool *pgxpool.Pool, shopID int64, query string) (string, error) {
	if utf8.RuneCountInString(query) > 200 {
		return "", nil
	}
	rows, err := pool.Query(ctx, `SELECT concat_ws(' ', p.name, p.brand, p.tags, c.name) FROM products p
		JOIN shops s ON s.id = p.shop_id LEFT JOIN categories c ON c.id = p.category_id
		WHERE `+visible+" AND ($1 = 0 OR p.shop_id = $1) ORDER BY p.id DESC LIMIT $2", shopID, vocabularyProducts)
	if err != nil {
		return "", err
	}
	texts, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", err
	}
	return correct(query, searchWords(strings.Join(texts, " "))), nil
}

func searchWords(text string) []string {
	return strings.FieldsFunc(normalize(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func normalize(s string) string { return strings.ReplaceAll(strings.ToLower(s), "ё", "е") }

// correct заменяет незнакомые слова ближайшими из словаря. Короткие слова не трогаем:
// в них одна буква меняет смысл.
func correct(query string, vocabulary []string) string {
	count := map[string]int{}
	for _, w := range vocabulary {
		count[w]++
	}
	words := searchWords(query)
	changed := false
	for i, word := range words {
		length := utf8.RuneCountInString(word)
		if length < 4 || count[word] > 0 {
			continue
		}
		limit := 1
		if length >= 7 {
			limit = 2
		}
		best, bestDistance := "", limit+1
		for w, n := range count {
			if utf8.RuneCountInString(w) < 4 {
				continue
			}
			d := distance(word, w, limit)
			// При равном расстоянии берём частое слово, затем по алфавиту, чтобы ответ не менялся от запуска к запуску.
			if d < bestDistance || d == bestDistance && d <= limit && (n > count[best] || n == count[best] && w < best) {
				best, bestDistance = w, d
			}
		}
		if best != "" {
			words[i], changed = best, true
		}
	}
	if !changed {
		return ""
	}
	return strings.Join(words, " ")
}

// distance — расстояние Дамерау — Левенштейна: замена, пропуск, лишняя буква и перестановка соседних.
// Если оно заведомо больше limit, возвращает limit+1.
func distance(a, b string, limit int) int {
	x, y := []rune(a), []rune(b)
	if len(x)-len(y) > limit || len(y)-len(x) > limit {
		return limit + 1
	}
	var before []int
	prev := make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur := make([]int, len(y)+1)
		cur[0] = i
		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				cur[j] = min(cur[j], before[j-2]+1)
			}
		}
		if slices.Min(cur) > limit && slices.Min(prev) > limit {
			return limit + 1
		}
		before, prev = prev, cur
	}
	return min(prev[len(y)], limit+1)
}
