package ai

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type scriptedLLM struct {
	answers []string
	prompts []string
}

func (s *scriptedLLM) Name() string { return "scripted" }
func (s *scriptedLLM) Complete(_ context.Context, _, user string) (string, error) {
	s.prompts = append(s.prompts, user)
	if len(s.answers) < len(s.prompts) {
		return "", errors.New("нет ответа")
	}
	return s.answers[len(s.prompts)-1], nil
}

var testStats = priceStats{Count: 4, Min: 350, Avg: 1490, Max: 2890, Suggested: 1490, Basis: basisSimilar}

const goodPrice = "Рекомендуемая цена 1 490 ₽ совпадает со средней по рынку. Она выше минимальной 350 ₽ и ниже максимальной 2890 ₽. Проверьте фотографии в карточке."

func TestCleanText(t *testing.T) {
	got := cleanText("## Заголовок\n**Секатор**  режет 🌿\n\n\n- лёгкий")
	if got != "Заголовок\n\nСекатор режет\n\nлёгкий" {
		t.Fatalf("%q", got)
	}
}

func TestPriceProblems(t *testing.T) {
	input := priceUser("Плед", "", "", testStats)
	if p := priceProblems(goodPrice, input, testStats); len(p) != 0 {
		t.Fatalf("верный ответ отклонён: %v", p)
	}
	if p := priceProblems(strings.Replace(goodPrice, "Проверьте", "Снизьте на 15 процентов и проверьте", 1), input, testStats); len(p) != 1 || !strings.Contains(p[0], "15") {
		t.Fatalf("выдуманное число не найдено: %v", p)
	}
	if p := priceProblems("Цена хорошая. Она близка к рынку.", input, testStats); len(p) != 1 {
		t.Fatalf("не замечено отсутствие цены: %v", p)
	}
}

func TestDescriptionProblems(t *testing.T) {
	input := descriptionUser("Секатор", "", "дружелюбный", []Attribute{{"Длина", "21 см"}}, nil)
	good := strings.Repeat("удобный секатор для сада ", 10) + "\n\n" + strings.Repeat("длина составляет 21 см ", 10)
	if p := descriptionProblems(cleanText(good), input); len(p) != 0 {
		t.Fatalf("верный ответ отклонён: %v", p)
	}
	bad := "Конечно! " + cleanText(good) + " Гарантия 2 года."
	if p := descriptionProblems(bad, input); len(p) != 3 {
		t.Fatalf("ожидались вступление, гарантия и число: %v", p)
	}
}

func TestGenerateRetriesOnce(t *testing.T) {
	input := priceUser("Плед", "", "", testStats)
	llm := &scriptedLLM{answers: []string{"Поставьте 5000 ₽. Это выгодно.", goodPrice}}
	text, err := generatePrice(context.Background(), llm, "", input, testStats)
	if err != nil || text != goodPrice || len(llm.prompts) != 2 || !strings.Contains(llm.prompts[1], "5000") {
		t.Fatalf("нужен исправленный ответ со второй попытки: %q %v", text, err)
	}
	llm = &scriptedLLM{answers: []string{"Поставьте 5000 ₽.", "Поставьте 7000 ₽."}}
	if text, err = generatePrice(context.Background(), llm, "", input, testStats); err != nil || text != fallbackPrice(testStats) {
		t.Fatalf("неверные цифры нельзя показывать продавцу: %q %v", text, err)
	}
	if _, err = generatePrice(context.Background(), &scriptedLLM{}, "", input, testStats); err == nil {
		t.Fatal("ошибка провайдера должна возвращаться")
	}
}

func TestSimilarWords(t *testing.T) {
	if got := similarWords("Секатор садовый 21 см (new)"); got != "Секатор or садовый" {
		t.Fatalf("%q", got)
	}
}

func TestMissingFacts(t *testing.T) {
	input := descriptionUser("Плед флисовый", "Декор", "дружелюбный", []Attribute{{Name: "Размер", Value: "150×200 см"}, {Name: "Материал", Value: "флис"}}, []string{"плед 2026"})
	if p := missingFacts("Мягкий плед из флиса, размер 150×200 см.", input); len(p) != 0 {
		t.Errorf("верный текст отклонён: %v", p)
	}
	// Настоящий ответ модели: неверный размер словами.
	if p := missingFacts("Плед размером девятнадцать на двадцать сантиметров.", input); len(p) != 1 {
		t.Errorf("число словами не замечено: %v", p)
	}
	if p := missingFacts("Уютная вещь 150×200 см.", input); len(p) != 1 {
		t.Errorf("пропажа названия не замечена: %v", p)
	}
	if !leakRe.MatchString("Органайзер имеет тон текста: дружелюбный.") {
		t.Error("служебное поле в тексте не замечено")
	}
	if len(commonProblems("Привет! Удобный плед.", input)) == 0 {
		t.Error("приветствие не замечено")
	}
}
