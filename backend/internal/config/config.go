package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
)

type Config struct {
	Port        string
	DatabaseURL string
	JWTSecret   string
	CORSOrigin  string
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
	// Сети прокси, которым разрешено передавать IP клиента в X-Real-IP / X-Forwarded-For.
	TrustedProxies []*net.IPNet
}

// По умолчанию доверяем локальным и частным сетям: там работают фронтенд и docker-сеть.
const defaultTrustedProxies = "127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7"

func Load() (*Config, error) {
	c := &Config{
		Port:        getenv("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   os.Getenv("JWT_SECRET"),
		CORSOrigin:  getenv("CORS_ORIGIN", "*"),
		LLMURL:      os.Getenv("LLM_API_URL"),
		LLMKey:      os.Getenv("LLM_API_KEY"),
		LLMModel:    getenv("LLM_MODEL", "gpt-4o-mini"),

		CPPublicID:   os.Getenv("CLOUDPAYMENTS_PUBLIC_ID"),
		CPAPISecret:  os.Getenv("CLOUDPAYMENTS_API_SECRET"),
		CPPublicDemo: os.Getenv("CLOUDPAYMENTS_PUBLIC_DEMO") == "true",
		RateLimit:    os.Getenv("RATE_LIMIT") != "off",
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
	if c.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is not set")
	}
	if len(c.JWTSecret) < 16 {
		return nil, errors.New("JWT_SECRET must be at least 16 characters")
	}
	return c, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
