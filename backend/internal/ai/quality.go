package ai

import (
	"context"
	"fmt"
	"log"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Проверка ответа модели перед показом продавцу. Те же правила использует набор запросов из eval_test.go.

const llmTimeout = 30 * time.Second

var (
	thousandsRe = regexp.MustCompile(`(\d)[ \x{00a0}\x{202f}](\d{3})(\D|$)`)
	numberRe    = regexp.MustCompile(`\d+(?:[.,]\d+)?`)
	markdownRe  = regexp.MustCompile("(?m)\\*\\*|__|```[a-z]*|^\\s*#+\\s*|^\\s*[-*•]\\s+")
	metaRe      = regexp.MustCompile(`(?i)^\s*(привет|здравствуй|добрый день|конечно|разумеется|вот (ваше|готовое|описание|текст)|готово|описание( товара)?:|как (ии|языковая модель)|к сожалению)`)
	// Служебные поля запроса, попавшие в описание.
	leakRe     = regexp.MustCompile(`(?i)тон(ом)? текста|ключев(ые|ых) слов`)
	sentenceRe = regexp.MustCompile(`[.!?…]+(\s|$)`)
	// Обещания, которые нельзя давать, если их нет в данных о товаре.
	claims = []string{"гаранти", "сертифи", "бесплатн", "скидк", "бестселлер", "самый продаваем", "лучший на рынке"}
)

// cleanText убирает то, что исправляется без модели: разметку, эмодзи и лишние пробелы.
func cleanText(s string) string {
	s = markdownRe.ReplaceAllString(strings.ReplaceAll(s, "\r\n", "\n"), "")
	s = strings.Map(func(r rune) rune {
		if r >= 0x1F000 || (r >= 0x2600 && r <= 0x27BF) || r == 0xFE0F || r == 0x200D {
			return -1
		}
		return r
	}, s)
	var paragraphs []string
	for _, line := range strings.Split(s, "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			paragraphs = append(paragraphs, line)
		}
	}
	return strings.Join(paragraphs, "\n\n")
}

func numbers(s string) []float64 {
	// «1 490» и «1 000 000» — это одно число.
	for prev := ""; prev != s; {
		prev = s
		s = thousandsRe.ReplaceAllString(s, "$1$2$3")
	}
	var out []float64
	for _, m := range numberRe.FindAllString(s, -1) {
		if v, err := strconv.ParseFloat(strings.Replace(m, ",", ".", 1), 64); err == nil {
			out = append(out, v)
		}
	}
	return out
}

func inventedNumbers(text string, allowed []float64) []string {
	var bad []string
	for _, n := range numbers(text) {
		ok := false
		for _, a := range allowed {
			// Модель может округлить 553.33 до 553.
			if math.Abs(n-a) < 0.005 || n == math.Round(a) {
				ok = true
				break
			}
		}
		if !ok {
			bad = append(bad, strconv.FormatFloat(n, 'f', -1, 64))
		}
	}
	return bad
}

func commonProblems(text, input string) []string {
	var out []string
	var letters, cyrillic int
	for _, r := range text {
		if unicode.IsLetter(r) {
			letters++
			if unicode.Is(unicode.Cyrillic, r) {
				cyrillic++
			}
		}
	}
	if letters == 0 || float64(cyrillic) < 0.7*float64(letters) {
		out = append(out, "текст должен быть на русском языке")
	}
	if metaRe.MatchString(text) {
		out = append(out, "нужен только готовый текст, без вступления")
	}
	lowText, lowInput := strings.ToLower(text), strings.ToLower(input)
	for _, c := range claims {
		if strings.Contains(lowText, c) && !strings.Contains(lowInput, c) {
			out = append(out, fmt.Sprintf("в данных нет сведений про «%s…», убери это", c))
		}
	}
	return out
}

// descriptionProblems: input — данные о товаре, которые получила модель.
func descriptionProblems(text, input string) []string {
	out := commonProblems(text, input)
	if n := len(strings.Fields(text)); n < 70 || n > 170 {
		out = append(out, fmt.Sprintf("нужно 80–150 слов, сейчас %d", n))
	}
	if n := len(strings.Split(text, "\n\n")); n != 2 {
		out = append(out, fmt.Sprintf("нужно ровно два абзаца, сейчас %d", n))
	}
	if bad := inventedNumbers(text, numbers(input)); len(bad) > 0 {
		out = append(out, "этих чисел нет в данных: "+strings.Join(bad, ", "))
	}
	if leakRe.MatchString(text) {
		out = append(out, "не упоминай тон текста и ключевые слова")
	}
	return append(out, missingFacts(text, input)...)
}

// maxFactLen: длинные значения — это обычно свободный текст, требовать из него каждое число не нужно.
const maxFactLen = 60

// missingFacts требует назвать товар и привести числа из характеристик цифрами. Без этого модель пишет числа словами
// («девятнадцать на двадцать» вместо «150×200»), и проверка на выдуманные числа такую ошибку не видит.
func missingFacts(text, input string) []string {
	var out []string
	low := strings.ReplaceAll(strings.ToLower(text), "ё", "е")
	found := numbers(text)
	for _, line := range strings.Split(input, "\n") {
		if line == "</товар>" {
			break
		}
		if name, ok := strings.CutPrefix(line, "Название: "); ok {
			if stem := nameStem(name); stem != "" && !strings.Contains(low, stem) {
				out = append(out, "назови товар, как в данных: "+truncateRunes(name, maxFactLen))
			}
			continue
		}
		fact, ok := strings.CutPrefix(line, "- ")
		if !ok || len([]rune(fact)) > maxFactLen {
			continue
		}
		for _, n := range numbers(fact) {
			if !slices.Contains(found, n) {
				out = append(out, "напиши цифрами, точно как в данных: "+fact)
				break
			}
		}
	}
	return out
}

// nameStem — начало первого слова названия, общее для разных падежей: «Перчатки» → «перча».
func nameStem(name string) string {
	words := strings.FieldsFunc(strings.ReplaceAll(strings.ToLower(name), "ё", "е"), func(r rune) bool { return !unicode.IsLetter(r) })
	if len(words) == 0 {
		return ""
	}
	r := []rune(words[0])
	if len(r) < 4 {
		return ""
	}
	return string(r[:min(len(r)-1, 5)])
}

func priceProblems(text, input string, st priceStats) []string {
	out := commonProblems(text, input)
	if n := len(sentenceRe.FindAllString(text, -1)); n < 2 || n > 6 {
		out = append(out, fmt.Sprintf("нужно 3–5 предложений, сейчас %d", n))
	}
	if bad := inventedNumbers(text, numbers(input)); len(bad) > 0 {
		out = append(out, "этих чисел нет в данных: "+strings.Join(bad, ", "))
	}
	named := false
	for _, n := range numbers(text) {
		named = named || math.Abs(n-st.Suggested) < 0.005 || n == math.Round(st.Suggested)
	}
	if !named {
		out = append(out, "не названа рекомендуемая цена "+rubles(st.Suggested)+" ₽")
	}
	return out
}

// generateChecked запрашивает текст и, если он нарушает правила, один раз просит модель исправить ошибки.
// Возвращает лучший вариант и оставшиеся замечания.
func generateChecked(ctx context.Context, llm Client, system, user string, check func(string) []string) (string, []string, error) {
	ask := func(prompt string) (string, error) {
		cctx, cancel := context.WithTimeout(ctx, llmTimeout)
		defer cancel()
		text, err := llm.Complete(cctx, system, prompt)
		return cleanText(text), err
	}
	text, err := ask(user)
	if err != nil {
		return "", nil, err
	}
	problems := check(text)
	if len(problems) == 0 {
		return text, nil, nil
	}
	second, err := ask(user + "\n\nТвой прошлый вариант:\n" + text + "\n\nОн нарушает правила: " + strings.Join(problems, "; ") +
		".\nНапиши исправленный вариант целиком. Верни только текст.")
	if err != nil {
		log.Printf("ai: повторный запрос не удался: %v", err)
		return text, problems, nil
	}
	if left := check(second); second != "" && len(left) < len(problems) {
		return second, left, nil
	}
	return text, problems, nil
}

func generateDescription(ctx context.Context, llm Client, system, user string) (string, error) {
	text, problems, err := generateChecked(ctx, llm, system, user, func(s string) []string { return descriptionProblems(s, user) })
	if err == nil && len(problems) > 0 {
		log.Printf("ai description: остались замечания: %s", strings.Join(problems, "; "))
	}
	return text, err
}

// generatePrice: неверные цифры в совете по цене опаснее сухого текста, поэтому при ошибках отдаём расчёт из БД.
func generatePrice(ctx context.Context, llm Client, system, user string, st priceStats) (string, error) {
	text, problems, err := generateChecked(ctx, llm, system, user, func(s string) []string { return priceProblems(s, user, st) })
	if err == nil && len(problems) > 0 {
		log.Printf("ai price: ответ модели заменён расчётом: %s", strings.Join(problems, "; "))
		return fallbackPrice(st), nil
	}
	return text, err
}
