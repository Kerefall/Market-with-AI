package ai

import (
	"context"
	"fmt"
	"log"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"shopai/internal/catalog"
	"shopai/internal/httpx"
	"shopai/internal/ratelimit"
)

// Помощник покупателя. Товары, цены и наличие всегда берутся из БД; модель лишь выбирает
// из найденного и объясняет выбор. Без модели отвечает обычный поиск по каталогу.

const (
	buyerTimeout       = 25 * time.Second
	buyerMaxMessages   = 40 // принимаем от клиента
	buyerHistory       = 8  // передаём модели
	buyerMaxRunes      = 2000
	buyerCandidates    = 24
	buyerMaxCards      = 4
	buyerPerMinute     = 30
	buyerPerDay        = 1000
	providerCatalog    = "catalog" // ответ собран поиском, без модели
	buyerProductsLabel = "ТОВАРЫ"
)

// Чат открыт без входа, а лимит по IP на хостинге может быть выключен, поэтому обращения к модели
// ограничены ещё и суммарно. Сверх лимита помощник не отказывает, а отвечает поиском.
var (
	buyerMinuteLimit = ratelimit.New(buyerPerMinute, time.Minute)
	buyerDayLimit    = ratelimit.New(buyerPerDay, 24*time.Hour)
)

type buyerMessage struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type buyerProduct struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	Price         float64 `json:"price"`
	OriginalPrice float64 `json:"original_price,omitempty"`
	Stock         int     `json:"stock"`
	Photo         string  `json:"photo"`

	category, description, attributes string
	matched                           bool
}

type buyerReply struct {
	Text     string         `json:"text"`
	Products []buyerProduct `json:"products"`
	Provider string         `json:"provider"`
}

// buyerQuery — то, что удалось понять из сообщений без модели.
type buyerQuery struct {
	last       string // последнее сообщение
	words      string // запрос по последнему сообщению
	allWords   string // запрос по всему диалогу: нужен для уточнений вроде «а подешевле?»
	links      []int64
	min, max   float64
	cheapFirst bool
}

// BuyerChat: POST /api/catalog/assistant
func (h *Handler) BuyerChat(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ShopID   int64          `json:"shop_id"`
		Messages []buyerMessage `json:"messages"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if msg := validateBuyer(in.Messages); msg != "" {
		httpx.Error(w, http.StatusBadRequest, msg)
		return
	}
	q := parseBuyer(in.Messages)
	found, note, err := h.buyerSearch(r.Context(), in.ShopID, q)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	reply := buyerFallback(q, found, note)
	if h.llm.Name() != "mock" && buyerAllowed() {
		if smart, err := h.buyerModel(r.Context(), in.Messages, q, found, note); err != nil {
			log.Printf("buyer assistant: %v", err)
		} else {
			reply = smart
		}
	}
	httpx.JSON(w, http.StatusOK, reply)
}

func buyerAllowed() bool {
	if ok, _ := buyerMinuteLimit.Allow("all"); !ok {
		return false
	}
	ok, _ := buyerDayLimit.Allow("all")
	return ok
}

func validateBuyer(messages []buyerMessage) string {
	if len(messages) == 0 || len(messages) > buyerMaxMessages {
		return "messages must contain 1 to 40 items"
	}
	for _, m := range messages {
		if m.Role != "user" && m.Role != "assistant" {
			return "message role must be user or assistant"
		}
		if m.Role == "user" && (strings.TrimSpace(m.Text) == "" || utf8.RuneCountInString(m.Text) > buyerMaxRunes) {
			return "message must contain 1 to 2000 characters"
		}
	}
	if messages[len(messages)-1].Role != "user" {
		return "last message must be from user"
	}
	return ""
}

// ---------- Разбор запроса ----------

const moneyNumber = `(\d{1,3}(?:[ \x{00a0}]\d{3})+|\d+(?:[.,]\d+)?)`

var (
	budgetRe = regexp.MustCompile(`(не дороже|дороже|не дешевле|дешевле|не больше|не более|максимум|бюджет|в пределах|от|до|за)?[^\d\pL]*` +
		moneyNumber + `(?:\s*[-–—]\s*` + moneyNumber + `)?\s*(₽|\pL+)?`)
	productLinkRe = regexp.MustCompile(`/catalog/(\d{1,18})`)
	cheapRe       = regexp.MustCompile(`дешевле|подешевле|недорог|бюджетн|самый дешев`)
)

// parseBudget понимает «до 1 500 ₽», «от 500 до 2 тыс», «бюджет 1000-2000», «1000 рублей».
// Числа с другими единицами («5 литров», «21 см») и маленькие числа без единиц ценой не считаются.
func parseBudget(text string) (low, high float64) {
	text = strings.ToLower(text)
	for {
		at := budgetRe.FindStringSubmatchIndex(text)
		if at == nil {
			break
		}
		m := budgetRe.FindStringSubmatch(text)
		// Слово после числа может начинать следующее условие («от 500 до 2000»), поэтому его не пропускаем.
		if text = text[at[1]:]; m[4] != "₽" {
			text = m[4] + text
		}
		keyword, unit := m[1], m[4]
		mult, money := 1.0, false
		switch {
		case unit == "₽" || unit == "р" || strings.HasPrefix(unit, "руб"):
			money = true
		case strings.HasPrefix(unit, "тыс") || unit == "к" || unit == "т":
			mult, money = 1000, true
		}
		first := parseMoney(m[2]) * mult
		// После числа может идти обычное слово: «до 1000 для мамы».
		plain := keyword != "" && first >= 100 && !isMeasure(unit)
		if !money && !plain {
			continue
		}
		if m[3] != "" {
			low, high = first, parseMoney(m[3])*mult
			continue
		}
		switch keyword {
		case "от", "дороже", "не дешевле":
			low = first
		default:
			high = first
		}
	}
	if high > 0 && low > high {
		low, high = high, low
	}
	return low, high
}

func parseMoney(s string) float64 {
	s = strings.NewReplacer(" ", "", "\u00a0", "", ",", ".").Replace(s)
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func isMeasure(unit string) bool {
	for _, p := range []string{"литр", "л", "мл", "см", "мм", "м", "кг", "г", "гр", "шт", "вт", "мач", "час", "дн", "лет", "год", "грамм", "метр"} {
		if unit == p || (utf8.RuneCountInString(p) > 2 && strings.HasPrefix(unit, p)) {
			return true
		}
	}
	return false
}

// Слова, которые есть почти в любом сообщении и ничего не говорят о товаре.
var buyerStop = []string{"помог", "помощ", "подбер", "подобр", "посовет", "порекоменд", "предлож", "покаж", "найд", "найти",
	"нужн", "нуже", "хочу", "хоте", "хотел", "ищу", "купить", "куплю", "выбр", "выбер", "товар", "магазин", "бюджет", "рубл", "руб",
	"тыс", "дорог", "дорож", "дешев", "деше", "подеше", "недорог", "максимум", "предел", "пожалуйст", "спасиб", "привет", "здравств",
	"можн", "может", "есть", "что", "как", "какой", "какие", "какая", "какую", "умеешь", "сравн", "ссылк", "вариант", "друг", "еще",
	"ещё", "лучш", "тебя", "меня", "мне", "это", "http", "https", "www", "catalog", "более", "больше", "меньше"}

func buyerWords(text string) string {
	text = strings.ToLower(productLinkRe.ReplaceAllString(text, " "))
	var words []string
	gift := false
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if utf8.RuneCountInString(w) < 3 || slices.Contains(words, w) || w == "and" || w == "not" ||
			slices.ContainsFunc(buyerStop, func(p string) bool { return strings.HasPrefix(w, p) }) {
			continue
		}
		gift = gift || strings.HasPrefix(w, "подар")
		words = append(words, w)
	}
	if gift {
		// Для поиска «подарок» и «подарки» — разные основы.
		words = append(words, "подарок", "подарки", "подарочный")
	}
	if len(words) > 40 {
		words = words[:40]
	}
	return strings.Join(words, " or ")
}

func parseBuyer(messages []buyerMessage) buyerQuery {
	q := buyerQuery{last: messages[len(messages)-1].Text}
	var all []string
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role != "user" {
			continue
		}
		all = append(all, messages[i].Text)
		// Действует последний названный бюджет.
		if q.min == 0 && q.max == 0 {
			q.min, q.max = parseBudget(messages[i].Text)
		}
	}
	for _, m := range productLinkRe.FindAllStringSubmatch(q.last, -1) {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			q.links = append(q.links, id)
		}
	}
	q.words, q.allWords = buyerWords(q.last), buyerWords(strings.Join(all, " "))
	q.cheapFirst = cheapRe.MatchString(strings.ToLower(q.last))
	return q
}

// ---------- Поиск ----------

// buyerNote уточняет, насколько найденное отвечает последнему сообщению.
type buyerNote int

const (
	noteExact      buyerNote = iota
	noteOverBudget           // по словам товары есть, но не в названную цену
	noteContext              // по последнему сообщению ничего, подошло только сказанное раньше
)

// buyerSearch возвращает сначала подходящие товары, затем остальные популярные (для модели).
func (h *Handler) buyerSearch(ctx context.Context, shopID int64, q buyerQuery) ([]buyerProduct, buyerNote, error) {
	hasBudget := q.min > 0 || q.max > 0
	var first []buyerProduct
	for i, words := range []string{q.words, q.allWords} {
		items, err := h.buyerProducts(ctx, shopID, words, q, true)
		if err != nil {
			return nil, noteExact, err
		}
		if hasMatch(items) {
			// «А подешевле?» само товар не называет, поэтому ответ по контексту здесь точный.
			if i == 1 && q.words != "" {
				return items, noteContext, nil
			}
			return items, noteExact, nil
		}
		if i == 0 {
			first = items
		}
		if hasBudget && (words != "" || len(q.links) > 0) {
			if items, err = h.buyerProducts(ctx, shopID, words, q, false); err != nil {
				return nil, noteExact, err
			}
			if hasMatch(items) {
				return items, noteOverBudget, nil
			}
		}
	}
	// Возможно, в запросе опечатка: пробуем ещё раз с исправленными словами.
	if q.words != "" {
		fixed, err := catalog.CorrectQuery(ctx, h.pool, shopID, strings.ReplaceAll(q.words, " or ", " "))
		if err != nil {
			return nil, noteExact, err
		}
		if fixed != "" {
			items, err := h.buyerProducts(ctx, shopID, strings.Join(strings.Fields(fixed), " or "), q, true)
			if err != nil {
				return nil, noteExact, err
			}
			if hasMatch(items) {
				return items, noteExact, nil
			}
		}
	}
	if hasBudget && len(first) == 0 {
		return first, noteOverBudget, nil
	}
	return first, noteExact, nil
}

func hasMatch(items []buyerProduct) bool { return len(items) > 0 && items[0].matched }

func (h *Handler) buyerProducts(ctx context.Context, shopID int64, words string, q buyerQuery, budget bool) ([]buyerProduct, error) {
	low, high := 0.0, 0.0
	if budget {
		low, high = q.min, q.max
	}
	links := q.links
	if links == nil {
		links = []int64{}
	}
	rows, err := h.pool.Query(ctx, `
		WITH base AS (
		  SELECT p.id, p.name, p.description, p.stock, p.price::float8 AS price,
		    effective_product_price(p.id, p.price, now())::float8 AS final,
		    COALESCE(c.name, '') AS category,
		    COALESCE((SELECT string_agg(a.name || ': ' || a.value, '; ' ORDER BY a.id) FROM product_attributes a WHERE a.product_id = p.id), '') AS attributes,
		    COALESCE((SELECT i.url FROM product_images i WHERE i.product_id = p.id ORDER BY i.sort_order, i.id LIMIT 1), '') AS photo,
		    p.search_vector || setweight(to_tsvector('russian', concat_ws(' ', c.name, parent.name)), 'B') AS vector
		  FROM products p JOIN shops s ON s.id = p.shop_id LEFT JOIN categories c ON c.id = p.category_id
		    LEFT JOIN categories parent ON parent.id = c.parent_id
		  WHERE p.deleted_at IS NULL AND p.status = 'published' AND NOT p.is_hidden AND s.status = 'approved' AND seller_active(s.owner_id)
		    AND p.stock > 0 AND ($1::bigint = 0 OR p.shop_id = $1)
		), ranked AS (
		  SELECT *, vector @@ websearch_to_tsquery('russian', $2) OR id = ANY($3) AS matched,
		    ts_rank(vector, websearch_to_tsquery('russian', $2)) + CASE WHEN id = ANY($3) THEN 10 ELSE 0 END AS rank
		  FROM base
		  WHERE ($4::float8 = 0 OR final >= $4) AND ($5::float8 = 0 OR final <= $5)
		)
		SELECT id, name, price, final, stock, photo, category, left(description, 300), left(attributes, 300), matched
		FROM ranked
		ORDER BY matched DESC, CASE WHEN $6 THEN final END, rank DESC,
		  (SELECT count(*) FROM order_items oi WHERE oi.product_id = ranked.id) DESC, id DESC
		LIMIT $7`, shopID, words, links, low, high, q.cheapFirst, buyerCandidates)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []buyerProduct{}
	for rows.Next() {
		var p buyerProduct
		var base float64
		if err := rows.Scan(&p.ID, &p.Name, &base, &p.Price, &p.Stock, &p.Photo, &p.category, &p.description, &p.attributes, &p.matched); err != nil {
			return nil, err
		}
		if p.Price < base {
			p.OriginalPrice = base
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

// ---------- Ответ без модели ----------

var (
	aboutRe   = regexp.MustCompile(`умеешь|умеет|кто ты|что ты можешь`)
	compareRe = regexp.MustCompile(`сравн`)
	thanksRe  = regexp.MustCompile(`спасиб|благодар`)
	orderRe   = regexp.MustCompile(`(где|статус|отслед|отмен).{0,20}заказ|доставк|возврат|верн[уё]т?ь? деньг`)
	giftRe    = regexp.MustCompile(`подар`)
)

func buyerFallback(q buyerQuery, found []buyerProduct, note buyerNote) buyerReply {
	text := strings.ToLower(q.last)
	say := func(s string, products []buyerProduct) buyerReply {
		if products == nil {
			products = []buyerProduct{}
		}
		return buyerReply{Text: s, Products: products, Provider: providerCatalog}
	}
	var matched []buyerProduct
	for _, p := range found {
		if p.matched && len(matched) < buyerMaxCards {
			matched = append(matched, p)
		}
	}
	popular := found[:min(len(found), 3)]
	named := q.words != "" || len(q.links) > 0
	switch {
	case aboutRe.MatchString(text):
		return say("Помогу найти товар в этом магазине, подобрать подарок под бюджет и сравнить варианты. Напишите, что ищете и на какую сумму рассчитываете.", nil)
	case orderRe.MatchString(text):
		return say("Заказы я не вижу. Статус можно посмотреть в разделе «Заказы» по номеру заказа и email.", nil)
	case thanksRe.MatchString(text) && !named:
		return say("Пожалуйста! Если захотите посмотреть другие варианты, напишите.", nil)
	case note == noteOverBudget && len(matched) == 0:
		return say("На такую сумму сейчас ничего нет. Попробуйте изменить бюджет.", nil)
	case note == noteOverBudget:
		return say("В этот бюджет ничего подходящего не попадает. Вот похожие товары по другой цене:", matched)
	case compareRe.MatchString(text) && named && len(matched) >= 2:
		return say(compareText(matched), matched)
	case compareRe.MatchString(text):
		return say("Напишите названия двух товаров из магазина или пришлите ссылки на них, и я покажу разницу.", nil)
	case note == noteContext && len(matched) > 0:
		return say("Именно такого я не нашла. Из того, о чём мы говорили раньше, есть:", matched)
	case giftRe.MatchString(text) && q.min == 0 && q.max == 0 && len(matched) > 0:
		return say("Вот варианты для подарка. Напишите, для кого он и какой бюджет, и я подберу точнее.", matched)
	case q.cheapFirst && !named && len(matched) > 0:
		return say("Вот самые доступные из подходящих:", matched)
	case len(matched) > 0:
		return say("Вот что нашлось в магазине:", matched)
	case (q.min > 0 || q.max > 0) && !named && len(popular) > 0:
		return say("Вот что есть в этом бюджете:", popular)
	case named && len(popular) > 0:
		return say("Такого товара я не нашла. Посмотрите, что выбирают другие покупатели:", popular)
	case named:
		return say("Такого товара я не нашла. Попробуйте описать его другими словами.", nil)
	}
	return say("Расскажите, что вы ищете: для кого покупка, какой бюджет и что особенно важно.", nil)
}

func compareText(items []buyerProduct) string {
	lines := []string{"Сравнила по данным из карточек:"}
	for _, p := range items {
		line := p.Name + ": " + priceText(p.Price)
		if p.attributes != "" {
			line += "; " + p.attributes
		}
		lines = append(lines, line+".")
	}
	return strings.Join(lines, "\n")
}

func priceText(v float64) string {
	s := strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
	whole, frac, _ := strings.Cut(s, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + " " + whole[i:]
	}
	if frac != "" {
		whole += "," + frac
	}
	return whole + " ₽"
}

// ---------- Ответ модели ----------

func (h *Handler) buyerModel(ctx context.Context, messages []buyerMessage, q buyerQuery, found []buyerProduct, note buyerNote) (buyerReply, error) {
	cctx, cancel := context.WithTimeout(ctx, buyerTimeout)
	defer cancel()
	raw, err := h.llm.Complete(cctx, BuyerSystem, buyerPrompt(messages, q, found, note))
	if err != nil {
		return buyerReply{}, err
	}
	reply, err := parseBuyerReply(raw, messages, found)
	reply.Provider = h.llm.Name()
	return reply, err
}

var (
	productsLineRe = regexp.MustCompile(`(?im)^[\s*_#-]*` + buyerProductsLabel + `[\s*_]*:(.*)$`)
	replyMoneyRe   = regexp.MustCompile(`(?i)` + moneyNumber + `\s*(?:₽|руб|р\.)`)
)

// parseBuyerReply отделяет текст от списка товаров и не пропускает выдуманное:
// карточки — только из найденных товаров, суммы — только из каталога или из слов покупателя.
var greetingRe = regexp.MustCompile(`(?i)^\s*(привет(ик|ствую)?|здравствуй(те)?|добр(ый|ое|ого) (день|вечер|утро|дня))([ ,][^.!?\n]{0,25})?[.!]+\s*`)

var greetedRe = regexp.MustCompile(`(?i)^\s*(привет|здравствуй|добр(ый|ое|ого) (день|вечер|утро|дня))`)

func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

func parseBuyerReply(raw string, messages []buyerMessage, found []buyerProduct) (buyerReply, error) {
	text := cleanText(productsLineRe.ReplaceAllString(raw, ""))
	// Люся уже поздоровалась в окне чата; отвечаем приветствием, только если поздоровался покупатель.
	if rest := greetingRe.ReplaceAllString(text, ""); rest != "" && !greetedRe.MatchString(messages[len(messages)-1].Text) {
		text = capitalize(rest)
	}
	if text == "" {
		return buyerReply{}, fmt.Errorf("пустой ответ модели")
	}
	known := []float64{}
	for _, p := range found {
		known = append(known, p.Price, p.OriginalPrice)
	}
	for _, m := range messages {
		if m.Role == "user" {
			low, high := parseBudget(m.Text)
			known = append(known, low, high)
			known = append(known, numbers(m.Text)...)
		}
	}
	for _, m := range replyMoneyRe.FindAllStringSubmatch(text, -1) {
		sum := parseMoney(m[1])
		if !slices.ContainsFunc(known, func(v float64) bool { return math.Abs(v-sum) < 1 }) {
			return buyerReply{}, fmt.Errorf("в ответе модели сумма %v, которой нет в каталоге", sum)
		}
	}
	reply := buyerReply{Text: truncateRunes(text, 1500), Products: []buyerProduct{}}
	var ids []string
	if m := productsLineRe.FindStringSubmatch(raw); m != nil {
		ids = regexp.MustCompile(`\d+`).FindAllString(m[1], -1)
	} else {
		// Модель забыла строку со списком: берём товары, названные в тексте.
		for _, p := range found {
			if strings.Contains(strings.ToLower(text), strings.ToLower(p.Name)) {
				ids = append(ids, strconv.FormatInt(p.ID, 10))
			}
		}
	}
	for _, id := range ids {
		i := slices.IndexFunc(found, func(p buyerProduct) bool { return strconv.FormatInt(p.ID, 10) == id })
		if i < 0 || len(reply.Products) == buyerMaxCards ||
			slices.ContainsFunc(reply.Products, func(p buyerProduct) bool { return p.ID == found[i].ID }) {
			continue
		}
		reply.Products = append(reply.Products, found[i])
	}
	return reply, nil
}
