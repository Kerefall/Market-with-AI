package admin

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
)

// Автопроверка только подсказывает администратору, на что посмотреть. Решение принимает он сам,
// поэтому редкие ложные срабатывания допустимы.
var (
	phoneRe     = regexp.MustCompile(`(?:^|[^\d+])(?:\+7|7|8)[\s\-()]*\d{3}[\s\-()]*\d{3}[\s\-]*\d{2}[\s\-]*\d{2}(?:$|\D)`)
	emailRe     = regexp.MustCompile(`[a-z0-9._%+\-]+@[a-z0-9\-]+(?:\.[a-z0-9\-]+)+`)
	linkRe      = regexp.MustCompile(`https?://|www\.|(?:^|[^\pL\d.])[a-z0-9а-я][a-z0-9а-я\-]*\.(?:ru|com|рф|net|org|su|shop|store|online|site|me)(?:$|[^\pL\d])`)
	messengerRe = regexp.MustCompile(`(?:^|\s)@[a-z0-9_]{4,}|telegram|whats\s?app|viber|телеграм|вотсап|ватсап|вацап|вайбер`)
)

// Слова сравниваются по началу, с «=» в начале — целиком.
var obscene = []string{"хуй", "хуе", "хуи", "пизд", "ебан", "ебат", "бляд", "мудак", "мудил", "гандон", "=бля", "=сука", "=суки"}
var prohibited = []string{"наркот", "марихуан", "кокаин", "мефедрон", "амфетамин", "сигарет", "вейп", "казино", "огнестрельн", "реплика", "=героин", "=оружие", "=оружия"}

func hasWord(words, list []string) bool {
	for _, word := range words {
		for _, item := range list {
			if exact, ok := strings.CutPrefix(item, "="); ok && word == exact || !ok && strings.HasPrefix(word, item) {
				return true
			}
		}
	}
	return false
}

func textFlags(text string) []string {
	text = strings.ReplaceAll(strings.ToLower(text), "ё", "е")
	flags := []string{}
	add := func(found bool, name string) {
		if found {
			flags = append(flags, name)
		}
	}
	add(phoneRe.MatchString(text), "phone")
	add(emailRe.MatchString(text), "email")
	add(linkRe.MatchString(emailRe.ReplaceAllString(text, " ")), "link")
	add(messengerRe.MatchString(text), "messenger")
	words := strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) })
	add(hasWord(words, obscene), "obscene")
	add(hasWord(words, prohibited), "prohibited")
	return flags
}

// withFlags дополняет запись списком подозрительных мест. Телефон и почта в контактах магазина законны,
// поэтому смотрим только тексты, которые видят покупатели.
func withFlags(item json.RawMessage) (json.RawMessage, error) {
	var record map[string]json.RawMessage
	if err := json.Unmarshal(item, &record); err != nil {
		return nil, err
	}
	var parts []string
	collect := func(from map[string]json.RawMessage, keys ...string) {
		for _, key := range keys {
			var s string
			if json.Unmarshal(from[key], &s) == nil && s != "" {
				parts = append(parts, s)
			}
		}
	}
	collect(record, "name", "description", "details", "brand", "tags", "variants", "body")
	var changes map[string]json.RawMessage
	if json.Unmarshal(record["pending_changes"], &changes) == nil {
		collect(changes, "name", "description")
	}
	for _, list := range []string{"attributes", "variant_rows"} {
		var rows []map[string]json.RawMessage
		if json.Unmarshal(record[list], &rows) == nil {
			for _, row := range rows {
				collect(row, "name", "value", "color", "size")
			}
		}
	}
	flags, err := json.Marshal(textFlags(strings.Join(parts, "\n")))
	if err != nil {
		return nil, err
	}
	record["flags"] = flags
	return json.Marshal(record)
}
