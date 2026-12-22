package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"shopai/internal/admin"
	"shopai/internal/ai"
	"shopai/internal/analytics"
	"shopai/internal/auth"
	"shopai/internal/buyer"
	"shopai/internal/catalog"
	"shopai/internal/config"
	"shopai/internal/docs"
	"shopai/internal/httpx"
	"shopai/internal/notify"
	"shopai/internal/order"
	"shopai/internal/payment"
	"shopai/internal/promotion"
	"shopai/internal/ratelimit"
	"shopai/internal/review"
	"shopai/internal/shop"
	"shopai/internal/upload"
	"shopai/internal/user"
)

func NewRouter(pool *pgxpool.Pool, cfg *config.Config) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, verifiedIP(cfg.CronSecret, cfg.OnVercel), realIP(cfg.TrustedProxies), accessLog, middleware.Recoverer, securityHeaders, cors(cfg.CORSOrigin))

	// Лимиты частоты запросов для публичных методов, которые можно перебирать или заспамить.
	limit := func(n int, per time.Duration, key ratelimit.KeyFunc) func(http.Handler) http.Handler {
		if !cfg.RateLimit {
			return func(h http.Handler) http.Handler { return h }
		}
		return ratelimit.New(n, per).Middleware(key)
	}
	// IP_RATE_LIMIT=off: прокси хостинга подставляет адрес сервера фронтенда, общий для всех посетителей
	// (так на Render). Проверенный адрес (см. verifiedIP) ограничиваем и тогда; лимиты по email и пользователю работают всегда.
	ipKey := clientIPKey
	if !cfg.IPRateLimit {
		ipKey = func(r *http.Request) string {
			if hasVerifiedIP(r) {
				return clientIPKey(r)
			}
			return ""
		}
	}
	// Вход, регистрация и письма: счётчик в базе, общий для всех экземпляров API (на Vercel их несколько).
	shared := func(name string, n int, per time.Duration, key ratelimit.KeyFunc, onlyFailed bool) func(http.Handler) http.Handler {
		if !cfg.RateLimit {
			return func(h http.Handler) http.Handler { return h }
		}
		return ratelimit.NewShared(pool, name, n, per).Middleware(key, onlyFailed)
	}
	// Удачные входы попытку не тратят.
	loginByIP := shared("login-ip", 10, time.Minute, ipKey, true)
	loginByEmail := shared("login-email", 20, 15*time.Minute, bodyEmailKey("email"), true)
	registerByIP := shared("register-ip", 10, time.Hour, ipKey, false)
	complaintsByIP := shared("complaint-ip", 10, time.Hour, ipKey, false)
	eventsByIP := limit(120, time.Minute, ipKey)
	ordersByIP := limit(20, time.Minute, ipKey)
	// Письмо о заказе уходит на указанный адрес: чужой ящик нельзя завалить заказами.
	ordersByEmail := limit(20, time.Hour, bodyEmailKey("customer_email"))
	quoteByIP := limit(30, time.Minute, ipKey)
	// Один общий лимит на поиск заказа по номеру и операции оплаты: мешает перебирать номера заказов.
	orderLookupByIP := limit(60, time.Minute, ipKey)
	reviewsByIP := limit(10, time.Minute, ipKey)
	// Выжимка отзывов обычно берётся из кеша, но промах кеша вызывает ИИ, поэтому лимит тоже нужен.
	summaryByIP := limit(60, time.Minute, ipKey)
	assistantByIP := limit(15, time.Minute, ipKey)
	// Восстановление пароля: не больше 3 писем в час на один адрес, чтобы им нельзя было заспамить ящик.
	forgotByIP := shared("forgot-ip", 10, time.Hour, ipKey, false)
	forgotByEmail := shared("forgot-email", 3, time.Hour, bodyEmailKey("email"), false)
	resetByIP := shared("reset-ip", 10, time.Minute, ipKey, false)
	// Смена пароля требует текущий пароль: ограничиваем подбор по угнанной сессии.
	userKey := func(r *http.Request) string {
		if c := auth.FromContext(r.Context()); c != nil {
			return "user:" + strconv.FormatInt(c.UserID, 10)
		}
		return ""
	}
	changePasswordByUser := shared("password-user", 10, 15*time.Minute, userKey, false)
	profileByUser := limit(30, 15*time.Minute, userKey)
	uploadsByUser := limit(60, 10*time.Minute, userKey)

	userH := user.NewHandler(user.NewService(user.NewRepository(pool), cfg.JWTSecret))
	shopH := shop.NewHandler(pool)
	uploadH := upload.NewHandler(pool)
	catalogH := catalog.NewHandler(pool)
	orderH := order.NewHandler(pool)
	orderH.RequirePayment(cfg.OnlinePayments())
	payH := payment.NewHandler(pool, cfg.CPPublicID, cfg.CPAPISecret)
	payH.EnablePublicDemo(cfg.CPPublicDemo)
	payH.OnPaid(order.NotifyPaid)
	aiH := ai.NewHandler(pool, ai.NewClient(cfg.LLMURL, cfg.LLMKey, cfg.LLMModel))
	analyticsH := analytics.NewHandler(pool)
	adminH := admin.NewHandler(pool)
	buyerH := buyer.NewHandler(pool)
	reviewH := review.NewHandler(pool)
	promotionH := promotion.NewHandler(pool)
	inbox := notify.NewInbox(pool)

	r.Get("/health", func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			httpx.JSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db unavailable"})
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	// Процесс жив, без проверки БД: для перезапуска контейнера при зависании, а не при сбое базы.
	r.Get("/health/live", func(w http.ResponseWriter, _ *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Swagger UI и спецификация OpenAPI для фронтендера
	r.Get("/openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		_, _ = w.Write(docs.Spec)
	})
	r.Get("/docs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", docs.SwaggerCSP)
		_, _ = w.Write([]byte(docs.SwaggerHTML))
	})

	r.Route("/api", func(r chi.Router) {
		// --- Публичные методы (покупатель без аккаунта) ---
		r.Get("/uploads/{name}", uploadH.Get)
		r.With(registerByIP).Post("/auth/register", userH.Register)
		r.With(loginByIP, loginByEmail).Post("/auth/login", userH.Login)
		r.With(forgotByIP, forgotByEmail).Post("/auth/password/forgot", userH.ForgotPassword)
		r.With(resetByIP).Post("/auth/password/reset", userH.ResetPassword)

		r.Get("/catalog/products", catalogH.PublicList)
		r.Get("/catalog/products/{id}", catalogH.PublicGet)
		r.Get("/catalog/products/{id}/related", catalogH.Related)
		r.Get("/catalog/categories", catalogH.Categories)
		r.With(assistantByIP, auth.Authenticate(cfg.JWTSecret), auth.ValidateUser(pool)).Post("/catalog/assistant", aiH.BuyerChat)
		r.With(eventsByIP).Post("/catalog/events", analyticsH.Event)
		r.Get("/catalog/shops", shopH.PublicList)
		r.Get("/catalog/shops/{id}", shopH.Public)
		r.Get("/catalog/shops/{id}/collections", promotionH.PublicCollections)

		r.Get("/payments/config", payH.Config)
		r.With(ordersByIP, ordersByEmail, auth.Optional(cfg.JWTSecret), auth.ValidateUser(pool)).Post("/orders", orderH.Create)
		r.With(auth.Optional(cfg.JWTSecret), auth.ValidateUser(pool)).Get("/catalog/products/{id}/reviews", reviewH.List)
		r.With(summaryByIP).Get("/catalog/products/{id}/reviews/summary", aiH.ReviewSummary)
		r.With(complaintsByIP, auth.Optional(cfg.JWTSecret), auth.ValidateUser(pool)).Post("/complaints", adminH.Complain)
		r.With(quoteByIP).Post("/promotions/quote", promotionH.Quote)
		r.With(orderLookupByIP).Get("/orders/{number}", orderH.Track)

		r.With(orderLookupByIP).Get("/orders/{number}/payment-intent", payH.Intent)
		r.With(orderLookupByIP).Post("/orders/{number}/payment/verify", payH.Verify)
		if payH.PublicDemoEnabled() {
			r.With(orderLookupByIP).Post("/orders/{number}/payment/demo-complete", payH.DemoComplete)
		}
		// Уведомления CloudPayments приходят с серверов провайдера и проверяются по подписи, их не ограничиваем.
		r.Post("/payments/cloudpayments/check", payH.Check)
		r.Post("/payments/cloudpayments/pay", payH.Pay)
		r.Post("/payments/cloudpayments/fail", payH.Fail)
		r.Post("/payments/cloudpayments/refund", payH.Refund)

		// --- Авторизованные ---
		r.Group(func(r chi.Router) {
			r.Use(auth.Authenticate(cfg.JWTSecret), auth.ValidateUser(pool))
			r.Get("/me", userH.Me)
			r.With(profileByUser).Patch("/me", userH.UpdateMe)
			r.With(changePasswordByUser).Post("/me/password", userH.ChangePassword)
			r.Post("/me/sessions/revoke", userH.RevokeSessions)
			r.Get("/buyer/addresses", buyerH.Addresses)
			r.Post("/buyer/addresses", buyerH.Addresses)
			r.Delete("/buyer/addresses/{id}", buyerH.DeleteAddress)
			r.Get("/buyer/favorites", buyerH.Favorites)
			r.Post("/buyer/favorites/{id}", buyerH.Favorites)
			r.Delete("/buyer/favorites/{id}", buyerH.Favorites)
			r.Get("/buyer/orders", orderH.Mine)
			r.Post("/buyer/orders/{number}/cancel", orderH.CancelMine)
			r.With(reviewsByIP).Post("/catalog/products/{id}/reviews", reviewH.Save)

			// Селлер
			r.Group(func(r chi.Router) {
				r.Use(auth.RequireRole("seller"))

				r.With(uploadsByUser).Post("/uploads", uploadH.Create)
				r.Get("/seller/stock-movements", catalogH.Movements)
				r.Post("/seller/products/{id}/stock-movements", catalogH.AdjustStock)
				r.Post("/shop", shopH.Create)
				r.Get("/shop", shopH.GetMine)
				r.Get("/shops", shopH.ListMine)
				r.Patch("/shop", shopH.Update)

				r.Get("/seller/products", catalogH.List)
				r.Post("/seller/products", catalogH.Create)
				r.Get("/seller/products/{id}", catalogH.Get)
				r.Patch("/seller/products/{id}", catalogH.Update)
				r.Delete("/seller/products/{id}", catalogH.Delete)
				r.Post("/seller/products/{id}/hide", catalogH.Hide())
				r.Post("/seller/products/{id}/show", catalogH.Show())
				r.Patch("/seller/products/{id}/stock", catalogH.SetStock)

				r.Get("/seller/orders", orderH.SellerList)
				r.Get("/seller/orders/{id}", orderH.SellerGet)
				r.Patch("/seller/orders/{id}/status", orderH.ChangeStatus)

				r.Get("/seller/analytics", analyticsH.Get)
				r.Get("/seller/stock-forecast", analyticsH.StockForecast)
				r.Get("/seller/notifications", inbox.List)
				r.Post("/seller/notifications/read", inbox.Read)

				r.With(aiH.Quota).Post("/ai/description", aiH.Description)
				r.With(aiH.Quota).Post("/ai/price", aiH.Price)
				r.With(aiH.Quota).Post("/ai/photo", aiH.Photo)
				r.With(aiH.Quota).Post("/ai/card", aiH.Card)
				r.With(aiH.Quota).Post("/ai/shop", aiH.ShopText)
				r.Get("/ai/conversations", aiH.Conversations)
				r.Delete("/ai/conversations/{id}", aiH.Conversations)
				r.Get("/ai/conversations/{id}/messages", aiH.Messages)
				r.Post("/ai/chat", aiH.Chat)
				r.Get("/seller/collections", promotionH.Collections)
				r.Post("/seller/collections", promotionH.SaveCollection)
				r.Patch("/seller/collections/{id}", promotionH.SaveCollection)
				r.Delete("/seller/collections/{id}", promotionH.DeleteCollection)
				r.Get("/seller/discounts", promotionH.Discounts)
				r.Post("/seller/discounts", promotionH.SaveDiscount)
				r.Patch("/seller/discounts/{id}", promotionH.SaveDiscount)
				r.Delete("/seller/discounts/{id}", promotionH.DeleteDiscount)
				r.Get("/seller/promotions", promotionH.List)
				r.Post("/seller/promotions", promotionH.Save)
				r.Patch("/seller/promotions/{id}", promotionH.Save)
				r.Delete("/seller/promotions/{id}", promotionH.Delete)
			})

			// Администратор
			r.Group(func(r chi.Router) {
				r.Use(auth.RequireRole("admin"))

				r.Get("/admin/users", userH.AdminList)
				r.Patch("/admin/users/{id}", userH.AdminUpdate)
				r.Get("/admin/products", adminH.Products)
				r.Get("/admin/shops", adminH.Shops)
				r.Patch("/admin/shops/{id}/status", adminH.ShopStatus)
				r.Get("/admin/reviews", adminH.Reviews)
				r.Patch("/admin/reviews/{id}", adminH.ModerateReview)
				r.Get("/admin/complaints", adminH.Complaints)
				r.Patch("/admin/complaints/{id}", adminH.ResolveComplaint)
				r.Get("/admin/journal", adminH.Journal)
				r.Get("/admin/collections", adminH.Collections)
				r.Patch("/admin/collections/{id}", adminH.ModerateCollection)
				r.Get("/admin/assistant-settings", adminH.AssistantSettings)
				r.Patch("/admin/assistant-settings", adminH.AssistantSettings)
				r.Get("/admin/moderation/shops", adminH.ShopsByStatus)
				r.Get("/admin/moderation/products", adminH.ProductsByStatus)
				r.Post("/admin/shops/{id}/moderate", adminH.ModerateShop)
				r.Post("/admin/products/{id}/moderate", adminH.ModerateProduct)
				r.Post("/admin/categories", adminH.CreateCategory)
			})
		})
	})
	return r
}
