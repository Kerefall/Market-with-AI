package notify

import (
	"fmt"
	"net/url"
	"strings"
)

// appURL — адрес витрины для ссылок в письмах (APP_URL). Задаётся при старте.
var appURL = "http://127.0.0.1:3000"

func SetAppURL(u string) {
	if u = strings.TrimRight(strings.TrimSpace(u), "/"); u != "" {
		appURL = u
	}
}

var statusNames = map[string]string{
	"new":        "новый",
	"assembling": "собирается",
	"shipped":    "отправлен",
	"delivered":  "доставлен",
	"cancelled":  "отменён",
}

func StatusName(s string) string {
	if n, ok := statusNames[s]; ok {
		return n
	}
	return s
}

type OrderLine struct {
	Name     string
	Quantity int
	Price    float64
}

func orderLink(number string) string {
	return appURL + "/catalog/orders/" + url.PathEscape(number)
}

func money(v float64) string { return fmt.Sprintf("%.2f ₽", v) }

func OrderCreatedBuyer(number string, total float64, lines []OrderLine) (subject, body string) {
	var b strings.Builder
	fmt.Fprintf(&b, "Здравствуйте!\n\nВаш заказ %s оформлен.\n\n", number)
	for _, l := range lines {
		fmt.Fprintf(&b, "• %s × %d — %s\n", l.Name, l.Quantity, money(l.Price*float64(l.Quantity)))
	}
	fmt.Fprintf(&b, "\nИтого: %s\n\nСтатус заказа: %s\n", money(total), orderLink(number))
	return "Заказ " + number + " оформлен", b.String()
}

func OrderCreatedSeller(number string, total float64, lines []OrderLine) (subject, body string) {
	var b strings.Builder
	fmt.Fprintf(&b, "Новый заказ %s на сумму %s.\n\n", number, money(total))
	for _, l := range lines {
		fmt.Fprintf(&b, "• %s × %d\n", l.Name, l.Quantity)
	}
	fmt.Fprintf(&b, "\nЗаказы магазина: %s/seller/orders\n", appURL)
	return "Новый заказ " + number, b.String()
}

func OrderStatusBuyer(number, status string) (subject, body string) {
	return "Заказ " + number + ": " + StatusName(status),
		fmt.Sprintf("Здравствуйте!\n\nСтатус заказа %s: %s.\n\nПодробнее: %s\n", number, StatusName(status), orderLink(number))
}

func OrderCancelledByBuyerSeller(number string) (subject, body string) {
	return "Заказ " + number + " отменён покупателем",
		fmt.Sprintf("Покупатель отменил заказ %s. Товар возвращён на склад.\n\nЗаказы магазина: %s/seller/orders\n", number, appURL)
}

func OrderExpiredBuyer(number string) (subject, body string) {
	return "Заказ " + number + " отменён",
		fmt.Sprintf("Здравствуйте!\n\nЗаказ %s отменён, потому что не был оплачен вовремя. Если он ещё нужен, оформите его заново: %s/catalog\n", number, appURL)
}

func OrderExpiredSeller(number string) (subject, body string) {
	return "Заказ " + number + " отменён: не оплачен",
		fmt.Sprintf("Заказ %s автоматически отменён, потому что покупатель его не оплатил. Товар возвращён на склад.\n", number)
}

func OrderPaidSeller(number string, total float64) (subject, body string) {
	return "Заказ " + number + " оплачен",
		fmt.Sprintf("Заказ %s оплачен на сумму %s. Можно собирать.\n\nЗаказы магазина: %s/seller/orders\n", number, money(total), appURL)
}

type StockLine struct {
	Name  string
	Stock int
}

func LowStockSeller(lines []StockLine) (subject, body string) {
	var b strings.Builder
	b.WriteString("После последнего заказа товар заканчивается:\n\n")
	for _, l := range lines {
		if l.Stock <= 0 {
			fmt.Fprintf(&b, "• %s — закончился\n", l.Name)
		} else {
			fmt.Fprintf(&b, "• %s — осталось %d шт.\n", l.Name, l.Stock)
		}
	}
	fmt.Fprintf(&b, "\nПополнить остатки: %s/seller/products\n", appURL)
	subject = "Заканчивается товар: " + lines[0].Name
	if len(lines) > 1 {
		subject = fmt.Sprintf("Заканчиваются товары (%d)", len(lines))
	}
	return subject, b.String()
}

func PasswordReset(token string) (subject, body string) {
	link := appURL + "/reset-password?token=" + url.QueryEscape(token)
	return "Восстановление пароля",
		"Здравствуйте!\n\nЧтобы задать новый пароль, перейдите по ссылке (действует 1 час):\n" + link +
			"\n\nЕсли вы не запрашивали восстановление, просто проигнорируйте это письмо.\n"
}

func PasswordChanged() (subject, body string) {
	return "Пароль изменён",
		"Здравствуйте!\n\nПароль от вашего аккаунта изменён, все входы на других устройствах завершены.\n" +
			"Если это были не вы, восстановите пароль и свяжитесь с поддержкой.\n"
}

// ShopModerated: decision — approved, rejected, blocked или changes_rejected.
func ShopModerated(name, decision, reason string) (subject, body string) {
	what := map[string]string{
		"approved":         "одобрен и виден покупателям",
		"rejected":         "не прошёл проверку",
		"blocked":          "заблокирован и скрыт от покупателей",
		"changes_rejected": "работает в прежнем виде: изменения не прошли проверку",
	}[decision]
	body = fmt.Sprintf("Здравствуйте!\n\nМагазин «%s» %s.\n", oneLine(name), what)
	if reason != "" {
		body += "\nПричина: " + reason + "\n"
	}
	return "Проверка магазина", body + fmt.Sprintf("\nПрофиль магазина: %s/seller/profile\n", appURL)
}

func ContentRejected(kind, name, reason, path string) (subject, body string) {
	return kind + ": нужны исправления",
		fmt.Sprintf("Здравствуйте!\n\n%s «%s»: проверка не пройдена.\n\nПричина: %s\n\nИсправьте и отправьте снова: %s%s\n", kind, oneLine(name), reason, appURL, path)
}

func EmailChanged(newEmail string) (subject, body string) {
	return "Адрес для входа изменён",
		"Здравствуйте!\n\nДля вашего аккаунта указан новый адрес: " + newEmail +
			".\n\nЕсли это сделали не вы, срочно обратитесь в поддержку.\n"
}
