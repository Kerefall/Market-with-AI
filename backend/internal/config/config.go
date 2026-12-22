package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port        string
	DatabaseURL string
	JWTSecret   string
	// Пароль демо-администратора вместо известного всем из репозитория. Пусто — не менять.
	AdminPassword string
	CORSOrigin    string
	// ИИ: любой OpenAI-совместимый API. Если LLM_API_URL пуст, работает демо-режим (шаблоны).
	LLMURL   string
	LLMKey   string
	LLMModel string
	// CloudPayments: без ключей онлайн-оплата недоступна.
	CPPublicID   string
	CPAPISecret  string
	CPPublicDemo bool
	// Лимиты частоты запросов (RATE_LIMIT=off отключает, например для нагрузочных тестов).
	RateLimit bool
	// IP_RATE_LIMIT=off отключает только лимиты по IP (если прокси хостинга не передаёт адрес посетителя).
	IPRateLimit bool
	// Сети прокси, которым разрешено передавать IP клиента в X-Real-IP / X-Forwarded-For.
	TrustedProxies []*net.IPNet
	// Через сколько неоплаченный заказ отменяется (только при включённой онлайн-оплате). 0 — никогда.
	OrderPaymentTimeout time.Duration
	// Адрес витрины для ссылок в письмах.
	AppURL string
	// SMTP для писем. Без SMTP_HOST письма только пишутся в лог.
	SMTPHost, SMTPPort, SMTPUser, SMTPPassword, SMTPFrom string
	// Ключ HTTP API Brevo: если задан, письма идут через него, а не через SMTP.
	BrevoAPIKey string
	// Остаток, ниже которого продавцу приходит письмо «товар заканчивается». 0 — не предупреждать.
	LowStockThreshold int
	// Сколько хранить отправленные письма и прочие служебные записи перед автоочисткой.
	RetentionDays int
	// CRON_SECRET включает режим для Vercel: фоновые задачи идут не в циклах, а по запросам к /internal/jobs.
	CronSecret string
	// OnVercel: платформа сама проставляет X-Real-IP, ему можно верить.
	OnVercel bool
}

// OnlinePayments: покупатель платит на сайте (ключи CloudPayments или учебный демо-режим).
func (c *Config) OnlinePayments() bool {
	return (c.CPPublicID != "" && c.CPAPISecret != "") || c.CPPublicDemo
}

// По умолчанию доверяем локальным и частным сетям: там работают фронтенд и docker-сеть.
const defaultTrustedProxies = "127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7"

func Load() (*Config, error) {
	c := &Config{
		Port:          getenv("PORT", "8080"),
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		JWTSecret:     os.Getenv("JWT_SECRET"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
		CORSOrigin:    getenv("CORS_ORIGIN", "*"),
		LLMURL:        os.Getenv("LLM_API_URL"),
		LLMKey:        os.Getenv("LLM_API_KEY"),
		LLMModel:      getenv("LLM_MODEL", "gpt-4o-mini"),

		CPPublicID:   os.Getenv("CLOUDPAYMENTS_PUBLIC_ID"),
		CPAPISecret:  os.Getenv("CLOUDPAYMENTS_API_SECRET"),
		CPPublicDemo: os.Getenv("CLOUDPAYMENTS_PUBLIC_DEMO") == "true",
		RateLimit:    os.Getenv("RATE_LIMIT") != "off",
		IPRateLimit:  os.Getenv("IP_RATE_LIMIT") != "off",

		AppURL:       getenv("APP_URL", "http://127.0.0.1:3000"),
		SMTPHost:     os.Getenv("SMTP_HOST"),
		SMTPPort:     getenv("SMTP_PORT", "587"),
		SMTPUser:     os.Getenv("SMTP_USER"),
		SMTPPassword: os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:     getenv("SMTP_FROM", "Market <no-reply@market.local>"),
		BrevoAPIKey:  os.Getenv("BREVO_API_KEY"),
		CronSecret:   os.Getenv("CRON_SECRET"),
		OnVercel:     os.Getenv("VERCEL") == "1",
	}
	for _, cidr := range strings.Split(getenv("TRUSTED_PROXIES", defaultTrustedProxies), ",") {
		if cidr = strings.TrimSpace(cidr); cidr == "" || cidr == "none" {
			continue
		}
		_, n, err := net.ParseCIDR(cidr)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES: %w", err)
		}
		c.TrustedProxies = append(c.TrustedProxies, n)
	}
	switch v := getenv("ORDER_PAYMENT_TIMEOUT", "1h"); v {
	case "0", "off":
	default:
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Minute {
			return nil, fmt.Errorf("ORDER_PAYMENT_TIMEOUT: нужна длительность от 1m, например 30m или 2h, либо off")
		}
		c.OrderPaymentTimeout = d
	}
	var err error
	if c.LowStockThreshold, err = intEnv("LOW_STOCK_THRESHOLD", 5, 0); err != nil {
		return nil, err
	}
	if c.RetentionDays, err = intEnv("RETENTION_DAYS", 30, 1); err != nil {
		return nil, err
	}
	if c.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is not set")
	}
	if len(c.JWTSecret) < 16 {
		return nil, errors.New("JWT_SECRET must be at least 16 characters")
	}
	if c.CronSecret != "" && len(c.CronSecret) < 16 {
		return nil, errors.New("CRON_SECRET must be at least 16 characters")
	}
	if c.CronSecret != "" && c.AdminPassword == "admin12345" {
		return nil, errors.New("ADMIN_PASSWORD: стандартный пароль известен всем, задайте другой")
	}
	return c, nil
}

func intEnv(key string, def, min int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < min {
		return 0, fmt.Errorf("%s: нужно целое число не меньше %d", key, min)
	}
	return n, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
