package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"shopai/internal/httpx"
	"shopai/internal/shop"
)

const (
	minReviewsForSummary = 3
	maxReviewsInPrompt   = 50
	maxReviewRunes       = 500
	maxSummaryRunes      = 700
)

type reviewForSummary struct {
	ID        int64
	Rating    int
	Body      string
	CreatedAt time.Time
}

type reviewSummary struct {
	Summary  *string `json:"summary"`
	Count    int     `json:"count"`
	Provider string  `json:"provider,omitempty"`
}

// summaryLocks: один пересчёт выжимки на товар одновременно, чтобы пачка запросов
// после модерации отзыва не вызывала ИИ несколько раз.
var summaryLocks sync.Map

// summaryFailures: после ошибки ИИ не повторяем тот же запрос на каждый просмотр товара.
var summaryFailures sync.Map

type summaryFailure struct {
	hash string
	at   time.Time
}

const summaryRetryAfter = 10 * time.Minute

func failedRecently(id int64, hash string) bool {
	v, ok := summaryFailures.Load(id)
	if !ok {
		return false
	}
	f := v.(summaryFailure)
	return f.hash == hash && time.Since(f.at) < summaryRetryAfter
}

// ReviewSummary: GET /api/catalog/products/{id}/reviews/summary — краткий пересказ опубликованных отзывов.
// Ошибка провайдера не ломает страницу товара: тогда summary = null.
func (h *Handler) ReviewSummary(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()
	var visible bool
	err := h.pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM products p JOIN shops s ON s.id=p.shop_id WHERE p.id=$1 AND "+shop.PublicProductSQL+")", id).Scan(&visible)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if !visible {
		httpx.Error(w, http.StatusNotFound, "product not found")
		return
	}
	reviews, total, err := h.publishedReviews(ctx, id)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	out := reviewSummary{Count: total}
	if total < minReviewsForSummary {
		httpx.JSON(w, http.StatusOK, out)
		return
	}
	hash := summaryHash(h.llm.Name(), reviews)

	if s, ok, err := h.cachedSummary(ctx, id, hash); err != nil {
		httpx.Internal(w, err)
		return
	} else if ok {
		out.Summary, out.Provider = &s, h.llm.Name()
		httpx.JSON(w, http.StatusOK, out)
		return
	}

	if failedRecently(id, hash) {
		httpx.JSON(w, http.StatusOK, out)
		return
	}
	mu, _ := summaryLocks.LoadOrStore(id, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	// Пока ждали блокировку, выжимку мог посчитать другой запрос.
	if s, ok, err := h.cachedSummary(ctx, id, hash); err != nil {
		httpx.Internal(w, err)
		return
	} else if ok {
		out.Summary, out.Provider = &s, h.llm.Name()
		httpx.JSON(w, http.StatusOK, out)
		return
	}

	if failedRecently(id, hash) {
		httpx.JSON(w, http.StatusOK, out)
		return
	}
	text, err := h.generateSummary(ctx, id, reviews, total)
	if err != nil {
		summaryFailures.Store(id, summaryFailure{hash, time.Now()})
		log.Printf("ai review summary: product %d: %v", id, err)
		httpx.JSON(w, http.StatusOK, out)
		return
	}
	if _, err := h.pool.Exec(ctx, `INSERT INTO review_summaries (product_id, summary, source_hash, provider, review_count)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (product_id) DO UPDATE SET summary = EXCLUDED.summary, source_hash = EXCLUDED.source_hash,
		  provider = EXCLUDED.provider, review_count = EXCLUDED.review_count, updated_at = now()`,
		id, text, hash, h.llm.Name(), total); err != nil {
		httpx.Internal(w, err)
		return
	}
	out.Summary, out.Provider = &text, h.llm.Name()
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) publishedReviews(ctx context.Context, productID int64) ([]reviewForSummary, int, error) {
	var total int
	if err := h.pool.QueryRow(ctx, "SELECT count(*) FROM reviews WHERE product_id = $1 AND status = 'published'", productID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := h.pool.Query(ctx, `SELECT id, rating, body, created_at FROM reviews
		WHERE product_id = $1 AND status = 'published' ORDER BY created_at DESC, id DESC LIMIT $2`, productID, maxReviewsInPrompt)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []reviewForSummary
	for rows.Next() {
		var rv reviewForSummary
		if err := rows.Scan(&rv.ID, &rv.Rating, &rv.Body, &rv.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, rv)
	}
	return out, total, rows.Err()
}

func (h *Handler) cachedSummary(ctx context.Context, productID int64, hash string) (string, bool, error) {
	var s string
	err := h.pool.QueryRow(ctx, "SELECT summary FROM review_summaries WHERE product_id = $1 AND source_hash = $2", productID, hash).Scan(&s)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return s, err == nil, err
}

// summaryHash меняется при публикации, правке (меняет created_at) или снятии отзыва, а также при смене провайдера.
func summaryHash(provider string, reviews []reviewForSummary) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|", provider)
	for _, rv := range reviews {
		fmt.Fprintf(h, "%d:%d|", rv.ID, rv.CreatedAt.UnixNano())
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (h *Handler) generateSummary(ctx context.Context, productID int64, reviews []reviewForSummary, total int) (string, error) {
	if h.llm.Name() == "mock" {
		return fallbackReviewSummary(reviews, total), nil
	}
	var name string
	if err := h.pool.QueryRow(ctx, "SELECT name FROM products WHERE id = $1", productID).Scan(&name); err != nil {
		return "", err
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	text, err := h.llm.Complete(cctx, ReviewSummarySystem, reviewSummaryUser(name, reviews, total))
	if err != nil {
		return "", err
	}
	return truncateRunes(strings.TrimSpace(text), maxSummaryRunes), nil
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:n])) + "…"
}
