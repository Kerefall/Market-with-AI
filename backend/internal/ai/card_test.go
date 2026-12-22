package ai

import (
	"context"
	"strings"
	"testing"
)

func TestGenerateCard(t *testing.T) {
	in := cardInput{Name: "Сквиш баттер", Description: "Мягкая игрушка", Keywords: []string{"сквиш"},
		Attributes: []Attribute{{Name: "Цвет", Value: "жёлтый"}, {Name: "Форма"}}}
	llm := &scriptedLLM{answers: []string{"не JSON", "```json\n" + `{"tips":["**Добавьте** фото","  "],"category":"игрушки",
		"attributes":[{"name":"цвет","value":"синий"},{"name":"Форма","value":"брусок масла"},{"name":"Длина","value":"12 см"},{"name":"","value":"x"}],
		"keywords":["Сквиш","антистресс","Антистресс"]}` + "\n```"}}
	got, err := generateCard(context.Background(), llm, "", "", in, []string{"Одежда", "Игрушки"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tips) != 1 || got.Tips[0] != "Добавьте фото" || got.Category != "Игрушки" {
		t.Fatalf("советы и категория: %+v", got)
	}
	// Заполненное не меняем, выдуманное число убираем.
	if len(got.Attributes) != 2 || got.Attributes[0].Value != "брусок масла" || got.Attributes[1] != (Attribute{Name: "Длина"}) {
		t.Fatalf("характеристики: %+v", got.Attributes)
	}
	if strings.Join(got.Keywords, "|") != "антистресс" {
		t.Fatalf("ключевые слова: %v", got.Keywords)
	}
	if _, err = parseCard(`{"category":"Нет такой"}`, in, nil); err == nil {
		t.Fatal("пустой ответ принят")
	}
}

func TestBuyerReplyGreetsOnce(t *testing.T) {
	for _, c := range [][3]string{
		{"хочу что-то с котиками", "Привет! К сожалению, такого нет.", "К сожалению, такого нет."},
		{"есть кружки?", "Здравствуйте, рада помочь! есть кружка.", "Есть кружка."},
		{"Привет, есть кружки?", "Привет! Есть кружка.", "Привет! Есть кружка."},
		{"спасибо", "Приветливый ночник ждёт вас!", "Приветливый ночник ждёт вас!"},
		{"кто ты", "Привет!", "Привет!"},
	} {
		got, err := parseBuyerReply(c[1]+"\nТОВАРЫ: нет", []buyerMessage{{"user", c[0]}}, nil)
		if err != nil || got.Text != c[2] {
			t.Errorf("%q: %q, %v", c[1], got.Text, err)
		}
	}
}
