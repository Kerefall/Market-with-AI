// Package notify — email-уведомления через очередь в БД (email_outbox).
// Письмо ставится в очередь в транзакции события, поэтому не теряется при сбое SMTP
// и не уходит, если транзакция откатилась.
package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DB — пул или транзакция pgx.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Enqueue ставит письмо в очередь. Некорректный адрес молча пропускается: событие важнее письма.
func Enqueue(ctx context.Context, db DB, to, subject, body string) error {
	addr, err := mail.ParseAddress(strings.TrimSpace(to))
	if err != nil {
		log.Printf("notify: пропуск письма %q: некорректный адрес", subject)
		return nil
	}
	_, err = db.Exec(ctx, "INSERT INTO email_outbox (to_email, subject, body) VALUES ($1, $2, $3)",
		addr.Address, oneLine(subject), body)
	return err
}

// SellerEmail — контактный email магазина, а если он не заполнен — email владельца.
func SellerEmail(ctx context.Context, db DB, shopID int64) (string, error) {
	var email string
	err := db.QueryRow(ctx, `SELECT COALESCE(NULLIF(s.email, ''), u.email) FROM shops s JOIN users u ON u.id = s.owner_id WHERE s.id = $1`, shopID).Scan(&email)
	return email, err
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

type Message struct {
	ID                int64 // номер в очереди; 0 — без очереди
	To, Subject, Body string
}

type Mailer interface {
	Send(ctx context.Context, m Message) error
}

// LogMailer печатает письма в лог: режим разработки без SMTP.
type LogMailer struct {
	// HideBody: на боевом сервере логи видят посторонние, а в письмах бывают ссылки для смены пароля.
	HideBody bool
}

func (l LogMailer) Send(_ context.Context, m Message) error {
	if l.HideBody {
		log.Printf("notify: почта не настроена, письмо %d «%s» не отправлено", m.ID, m.Subject)
		return nil
	}
	log.Printf("notify: [письмо без SMTP] кому: %s | тема: %s\n%s", m.To, m.Subject, m.Body)
	return nil
}

type SMTPMailer struct {
	Host, Port, User, Password, From string
}

func (s SMTPMailer) Send(ctx context.Context, m Message) error {
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return fmt.Errorf("SMTP_FROM: %w", err)
	}
	var msg bytes.Buffer
	fmt.Fprintf(&msg, "From: %s\r\n", from.String())
	fmt.Fprintf(&msg, "To: %s\r\n", m.To)
	fmt.Fprintf(&msg, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", oneLine(m.Subject)))
	fmt.Fprintf(&msg, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	if m.ID > 0 {
		// Одинаковый Message-ID при повторе позволяет почте получателя отбросить дубль.
		fmt.Fprintf(&msg, "Message-ID: <outbox-%d@%s>\r\n", m.ID, from.Address[strings.LastIndex(from.Address, "@")+1:])
	}
	msg.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	enc := base64.StdEncoding.EncodeToString([]byte(m.Body))
	for len(enc) > 76 {
		msg.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	msg.WriteString(enc + "\r\n")

	var auth smtp.Auth
	if s.User != "" {
		auth = smtp.PlainAuth("", s.User, s.Password, s.Host)
	}
	return s.deliver(ctx, auth, from.Address, m.To, msg.Bytes())
}

// deliver повторяет smtp.SendMail, но с ограничением по времени из ctx: зависший сервер не держит соединение.
func (s SMTPMailer) deliver(ctx context.Context, auth smtp.Auth, from, to string, msg []byte) error {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(s.Host, s.Port))
	if err != nil {
		return err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err = c.StartTLS(&tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if auth != nil {
		if ok, _ := c.Extension("AUTH"); !ok {
			return errors.New("smtp: сервер не поддерживает вход по паролю")
		}
		if err = c.Auth(auth); err != nil {
			return err
		}
	}
	if err = c.Mail(from); err != nil {
		return err
	}
	if err = c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err = w.Write(msg); err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	// Письмо принято: ошибка прощания с сервером не должна вызывать повторную отправку.
	_ = c.Quit()
	return nil
}

// SendPending отправляет письма из очереди, по одному в транзакции, пока они есть.
// FOR UPDATE SKIP LOCKED позволяет запускать обработчик на нескольких экземплярах API.
// Отмена ctx останавливает обработку между письмами: начатое письмо дописывается и отмечается
// отправленным, иначе после перезапуска оно ушло бы повторно.
func SendPending(ctx context.Context, pool *pgxpool.Pool, mailer Mailer) (sent int, err error) {
	for ctx.Err() == nil {
		ok, err := sendOne(context.WithoutCancel(ctx), pool, mailer)
		if err != nil || !ok {
			return sent, err
		}
		sent++
	}
	return sent, nil
}

// MaxAttempts — после стольких неудачных попыток письмо больше не отправляется.
const MaxAttempts = 8

func sendOne(ctx context.Context, pool *pgxpool.Pool, mailer Mailer) (bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var id int64
	var attempts int
	var m Message
	err = tx.QueryRow(ctx, `SELECT id, to_email, subject, body, attempts FROM email_outbox
		WHERE sent_at IS NULL AND attempts < $1 AND next_attempt_at <= now()
		ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED`, MaxAttempts).Scan(&id, &m.To, &m.Subject, &m.Body, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	m.ID = id
	sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	sendErr := mailer.Send(sctx, m)
	cancel()
	if sendErr != nil {
		// Пауза растёт: 1, 4, 9, 16... минут.
		backoff := time.Duration((attempts+1)*(attempts+1)) * time.Minute
		if _, err = tx.Exec(ctx, `UPDATE email_outbox SET attempts = attempts + 1, last_error = $2,
			next_attempt_at = now() + make_interval(secs => $3) WHERE id = $1`, id, dbText(sendErr.Error()), backoff.Seconds()); err != nil {
			return false, err
		}
		log.Printf("notify: письмо %d не отправлено, попытка %d: %v", id, attempts+1, sendErr)
		// Не прерываем цикл: остальные письма могут уйти.
		return true, tx.Commit(ctx)
	}
	// Текст отправленного письма не храним: в нём адреса покупателей и ссылки для смены пароля.
	if _, err = tx.Exec(ctx, "UPDATE email_outbox SET sent_at = now(), attempts = attempts + 1, last_error = '', body = '' WHERE id = $1", id); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// dbText убирает из ответа почтового сервера байты, которые PostgreSQL не примет: иначе попытка
// не запишется, и письмо навсегда останется первым в очереди.
func dbText(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, "?"), "\x00", "")
}

// Run раз в every отправляет накопившиеся письма, пока не отменён ctx.
func Run(ctx context.Context, pool *pgxpool.Pool, mailer Mailer, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if _, err := SendPending(ctx, pool, mailer); err != nil && ctx.Err() == nil {
			log.Printf("notify: очередь писем: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
