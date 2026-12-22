package ai

import (
	"context"
	"github.com/go-chi/chi/v5/middleware"
	"log"
	"net/http"
	"shopai/internal/auth"
	"shopai/internal/httpx"
	"strings"
)

type requestKey struct{}

func (h *Handler) Quota(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid := auth.FromContext(r.Context()).UserID
		ctx := r.Context()
		tx, err := h.pool.Begin(ctx)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		defer tx.Rollback(ctx)
		_, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", uid)
		var count, limit int
		if err == nil {
			err = tx.QueryRow(ctx, "SELECT daily_limit,(SELECT count(*) FROM ai_requests WHERE user_id=$1 AND created_at>=date_trunc('day',now())) FROM assistant_settings WHERE id=true", uid).Scan(&limit, &count)
		}
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		if count >= limit {
			httpx.Error(w, 429, "daily AI request limit reached")
			return
		}
		var id int64
		typ := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		err = tx.QueryRow(ctx, "INSERT INTO ai_requests(user_id,type,status) VALUES($1,$2,'error') RETURNING id", uid, typ).Scan(&id)
		if err == nil {
			err = tx.Commit(ctx)
		}
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r.WithContext(context.WithValue(ctx, requestKey{}, id)))
		// Запрос отклонён до обращения к ИИ (неверные поля, модель не настроена): попытку возвращаем.
		if s := ww.Status(); s == 400 || s == 404 || s == 503 {
			if _, err = h.pool.Exec(context.WithoutCancel(ctx), "DELETE FROM ai_requests WHERE id=$1", id); err != nil {
				log.Printf("ai quota: %v", err)
			}
		}
	})
}
