package main

import (
	"context"
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"shopai/internal/cleanup"
	"shopai/internal/config"
	"shopai/internal/db"
	"shopai/internal/httpapi"
	"shopai/internal/jobs"
	"shopai/internal/notify"
	"shopai/internal/order"
	"shopai/internal/payment"
	"shopai/internal/user"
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

	adminPassword := cfg.AdminPassword
	if adminPassword == "" && cfg.CronSecret != "" {
		// Боевой режим без ADMIN_PASSWORD: известный всем пароль администратора заменяем случайным.
		adminPassword = rand.Text()
	}
	if adminPassword != "" {
		if err := user.ReplaceDemoAdminPassword(ctx, pool, adminPassword); err != nil {
			log.Fatalf("ADMIN_PASSWORD: %v", err)
		}
	}

	notify.SetAppURL(cfg.AppURL)
	var mailer notify.Mailer = notify.LogMailer{HideBody: cfg.CronSecret != ""}
	if cfg.BrevoAPIKey != "" {
		mailer = notify.BrevoMailer{APIKey: cfg.BrevoAPIKey, From: cfg.SMTPFrom}
		log.Printf("notify: письма через API Brevo от %s", cfg.SMTPFrom)
	} else if cfg.SMTPHost != "" {
		mailer = notify.SMTPMailer{Host: cfg.SMTPHost, Port: cfg.SMTPPort, User: cfg.SMTPUser, Password: cfg.SMTPPassword, From: cfg.SMTPFrom}
		log.Printf("notify: письма через SMTP %s:%s", cfg.SMTPHost, cfg.SMTPPort)
	} else {
		log.Println("notify: SMTP_HOST не задан, письма пишутся в лог")
	}
	order.SetLowStockThreshold(cfg.LowStockThreshold)

	// Фоновые задачи останавливаются по ctx; перед закрытием пула дожидаемся их завершения.
	var workers sync.WaitGroup
	background := func(run func()) {
		workers.Add(1)
		go func() { defer workers.Done(); run() }()
	}
	refunds := payment.NewHandler(pool, cfg.CPPublicID, cfg.CPAPISecret)
	refunds.EnablePublicDemo(cfg.CPPublicDemo)
	// Автоотмена резервов включается только при настроенной онлайн-оплате.
	var orderTimeout time.Duration
	if cfg.OnlinePayments() {
		orderTimeout = cfg.OrderPaymentTimeout
	}
	handler := httpapi.NewRouter(pool, cfg)
	if cfg.CronSecret != "" {
		// Между запросами процесс заморожен: задачи запускают фронтенд и cron через /internal/jobs.
		runner := jobs.Runner{Pool: pool, Mailer: mailer, Refunds: refunds, OrderTimeout: orderTimeout, RetentionDays: cfg.RetentionDays}
		mux := http.NewServeMux()
		mux.Handle("GET /internal/jobs", runner.Handler(cfg.CronSecret))
		mux.Handle("POST /internal/jobs", runner.Handler(cfg.CronSecret))
		mux.Handle("/", handler)
		handler = mux
		log.Println("jobs: фоновые задачи запускаются запросами к /internal/jobs")
	} else {
		background(func() { notify.Run(ctx, pool, mailer, 5*time.Second) })
		background(func() { refunds.RunRefunds(ctx) })
		background(func() { cleanup.Loop(ctx, pool, cfg.RetentionDays, 24*time.Hour) })
		if orderTimeout > 0 {
			background(func() { order.RunExpiry(ctx, pool, orderTimeout, time.Minute) })
		}
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      3 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case <-ctx.Done():
		log.Println("остановка: дожидаемся текущих запросов и фоновых задач")
	case err := <-serverErr:
		// Не log.Fatal: иначе отложенные pool.Close и остановка фоновых задач не выполнятся.
		log.Printf("server: %v", err)
		stop()
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("остановка HTTP: %v", err)
	}
	done := make(chan struct{})
	go func() { workers.Wait(); close(done) }()
	select {
	case <-done:
	case <-shutdownCtx.Done():
		log.Println("остановка: фоновые задачи не успели завершиться")
	}
	log.Println("stopped")
}
