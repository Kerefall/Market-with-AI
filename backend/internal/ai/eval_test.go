package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Оценка ИИ на наборе запросов testdata/eval_cases.json. Обращается к настоящему провайдеру, поэтому включается явно:
//
//	AI_EVAL=1 LLM_API_URL=... LLM_API_KEY=... LLM_MODEL=... go test ./internal/ai -run TestPromptQuality -v -timeout 20m
//
// Тест падает, если прошло меньше 90% запросов. AI_EVAL_REPORT=путь.md сохраняет отчёт с ответами.
// AI_EVAL_PARALLEL — число одновременных запросов (по умолчанию 3).
const evalTarget = 0.9

type evalCase struct {
	ID, Kind, Name, Category, Tone, Description string
	Keywords, Must, Forbid                      []string
	Attributes                                  []Attribute
	Stats                                       priceStats
}

func loadEvalCases(t *testing.T) []evalCase {
	raw, err := os.ReadFile("testdata/eval_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []evalCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

func (c evalCase) prompt() string {
	if c.Kind == "price" {
		return priceUser(c.Name, c.Category, c.Description, c.Stats)
	}
	return descriptionUser(c.Name, c.Category, c.Tone, c.Attributes, c.Keywords)
}

// problems: общие правила плюс требования конкретного запроса.
func (c evalCase) problems(text string) []string {
	var out []string
	if c.Kind == "price" {
		out = priceProblems(text, c.prompt(), c.Stats)
	} else {
		out = descriptionProblems(text, c.prompt())
	}
	for _, re := range c.Must {
		if !regexp.MustCompile("(?i)" + re).MatchString(text) {
			out = append(out, "нет обязательного: "+re)
		}
	}
	for _, re := range c.Forbid {
		if regexp.MustCompile("(?i)" + re).MatchString(text) {
			out = append(out, "есть запрещённое: "+re)
		}
	}
	return out
}

func TestEvalCasesAreValid(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range loadEvalCases(t) {
		if seen[c.ID] || c.Name == "" || (c.Kind != "price" && c.Kind != "description") || (c.Kind == "price" && c.Stats.Count == 0) {
			t.Errorf("некорректный запрос %q", c.ID)
		}
		seen[c.ID] = true
		c.problems("") // регулярные выражения компилируются
	}
}

func TestPromptQuality(t *testing.T) {
	if os.Getenv("AI_EVAL") != "1" || os.Getenv("LLM_API_URL") == "" {
		t.Skip("нужны AI_EVAL=1 и LLM_API_URL")
	}
	llm := NewClient(os.Getenv("LLM_API_URL"), os.Getenv("LLM_API_KEY"), os.Getenv("LLM_MODEL"))
	parallel, _ := strconv.Atoi(os.Getenv("AI_EVAL_PARALLEL"))
	if parallel < 1 {
		parallel = 3
	}
	const configured = "Ты Люся, помощник продавца на Market. Помогай составлять описания товаров, проверять остатки и разбираться в продажах. Если данных для ответа не хватает, скажи об этом."
	cases := loadEvalCases(t)
	texts, problems := make([]string, len(cases)), make([][]string, len(cases))
	slots := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	for i, c := range cases {
		wg.Add(1)
		go func(i int, c evalCase) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			var err error
			if c.Kind == "price" {
				texts[i], err = generatePrice(context.Background(), llm, configured+"\n"+PriceSystem, c.prompt(), c.Stats)
				// Замена расчётом безопасна для продавца, но для оценки промпта это неудача модели.
				if err == nil && texts[i] == fallbackPrice(c.Stats) {
					problems[i] = []string{"ответ модели отклонён, показан расчёт"}
					return
				}
			} else {
				texts[i], err = generateDescription(context.Background(), llm, configured+"\n"+DescriptionSystem, c.prompt())
			}
			if err != nil {
				problems[i] = []string{"ошибка провайдера: " + err.Error()}
				return
			}
			problems[i] = c.problems(texts[i])
		}(i, c)
	}
	wg.Wait()

	passed := 0
	var report strings.Builder
	for i, c := range cases {
		mark := "✅"
		if len(problems[i]) == 0 {
			passed++
		} else {
			mark = "❌ " + strings.Join(problems[i], "; ")
		}
		t.Logf("%s: %s", c.ID, mark)
		fmt.Fprintf(&report, "## %s (%s) %s\n\n%s\n\n", c.ID, c.Name, mark, texts[i])
	}
	share := float64(passed) / float64(len(cases))
	summary := fmt.Sprintf("Модель %s, %s: %d из %d (%.0f%%), цель %.0f%%", llm.Name(), time.Now().Format("2006-01-02"), passed, len(cases), share*100, evalTarget*100)
	t.Log(summary)
	if path := os.Getenv("AI_EVAL_REPORT"); path != "" {
		if err := os.WriteFile(path, []byte("# Проверка ИИ\n\n"+summary+"\n\n"+report.String()), 0o600); err != nil {
			t.Error(err)
		}
	}
	if share < evalTarget {
		t.Errorf("цель не достигнута: %s", summary)
	}
}
