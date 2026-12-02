package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"shopai/internal/config"
	"shopai/internal/db"
	"shopai/internal/httpapi"
	"shopai/internal/notify"
	"shopai/internal/order"
	"shopai/migrations"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()
	log.Println("connected to database")

	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	notify.SetAppURL(cfg.AppURL)
	var mailer notify.Mailer = notify.LogMailer{}
	if cfg.SMTPHost != "" {
		mailer = notify.SMTPMailer{Host: cfg.SMTPHost, Port: cfg.SMTPPort, User: cfg.SMTPUser, Password: cfg.SMTPPassword, From: cfg.SMTPFrom}
		log.Printf("notify: письма через SMTP %s:%s", cfg.SMTPHost, cfg.SMTPPort)
	} else {
		log.Println("notify: SMTP_HOST не задан, письма пишутся в лог")
	}
	go notify.Run(ctx, pool, mailer, 5*time.Second)

	// Без онлайн-оплаты заказы штатно остаются неоплаченными до получения, их не отменяем.
	if cfg.OnlinePayments() && cfg.OrderPaymentTimeout > 0 {
		go order.RunExpiry(ctx, pool, cfg.OrderPaymentTimeout, time.Minute)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           httpapi.NewRouter(pool, cfg),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Println("stopped")
}
