package upload

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg" // форматы для проверки размеров
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "golang.org/x/image/webp"

	"shopai/internal/auth"
	"shopai/internal/httpx"
)

// Handler хранит изображения в таблице uploads. Каталог UPLOAD_DIR остаётся источником для чтения
// файлов, загруженных до переноса в базу, и хранилищем, если база не подключена (тесты).
type Handler struct {
	pool *pgxpool.Pool
	dir  string
}

func NewHandler(pool *pgxpool.Pool) *Handler {
	dir := os.Getenv("UPLOAD_DIR")
	if dir == "" {
		dir = "uploads"
	}
	return &Handler{pool: pool, dir: dir}
}

const (
	maxSide    = 12000
	maxPixels  = 60_000_000
	maxPerDay  = 300       // файлов на продавца в сутки
	maxPerUser = 150 << 20 // байт на продавца всего: база на бесплатном тарифе небольшая

	// Имя файла случайное и неизменяемое, поэтому кешировать можно долго. Ошибки не кешируем.
	cacheControl = "public, max-age=86400"
)

var fileName = regexp.MustCompile(`^[a-f0-9]{32}\.(jpg|png|webp)$`)

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		httpx.Error(w, 400, "image is too large")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		httpx.Error(w, 400, "image is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (8<<20)+1))
	if err != nil || len(data) > 8<<20 {
		httpx.Error(w, 400, "image is too large")
		return
	}
	contentType := http.DetectContentType(data)
	ext := map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp"}[contentType]
	if ext == "" {
		httpx.Error(w, 400, "unsupported image type")
		return
	}
	// Проверяем, что это действительно картинка, а не файл с похожим началом, и что её размеры разумны.
	size, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		httpx.Error(w, 400, "unsupported image type")
		return
	}
	if size.Width < 1 || size.Height < 1 || size.Width > maxSide || size.Height > maxSide || size.Width*size.Height > maxPixels {
		httpx.Error(w, 400, "image dimensions are too large")
		return
	}
	var userID *int64
	if c := auth.FromContext(r.Context()); c != nil {
		userID = &c.UserID
	}
	if h.pool != nil && userID != nil {
		var today int
		var total int64
		if err = h.pool.QueryRow(r.Context(), `SELECT count(*) FILTER (WHERE created_at > now() - interval '1 day'),
			COALESCE(sum(octet_length(data)), 0) FROM uploads WHERE user_id = $1`, *userID).Scan(&today, &total); err != nil {
			httpx.Internal(w, err)
			return
		}
		if today >= maxPerDay || total+int64(len(data)) > maxPerUser {
			httpx.Error(w, http.StatusTooManyRequests, "image storage limit reached")
			return
		}
	}
	token := make([]byte, 16)
	if _, err = rand.Read(token); err != nil {
		httpx.Internal(w, err)
		return
	}
	name := hex.EncodeToString(token) + "." + ext
	if h.pool != nil {
		_, err = h.pool.Exec(r.Context(), "INSERT INTO uploads (name, content_type, data, user_id) VALUES ($1, $2, $3, $4)", name, contentType, data, userID)
	} else if err = os.MkdirAll(h.dir, 0755); err == nil {
		err = os.WriteFile(filepath.Join(h.dir, name), data, 0644)
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 201, map[string]string{"url": "/api/uploads/" + name})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if !fileName.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if h.pool != nil {
		var contentType string
		var data []byte
		var created time.Time
		err := h.pool.QueryRow(r.Context(), "SELECT content_type, data, created_at FROM uploads WHERE name = $1", name).Scan(&contentType, &data, &created)
		if err == nil {
			w.Header().Set("Content-Type", contentType)
			w.Header().Set("Cache-Control", cacheControl)
			http.ServeContent(w, r, name, created, bytes.NewReader(data))
			return
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			httpx.Internal(w, err)
			return
		}
	}
	// Файлы, загруженные до переноса изображений в базу.
	path := filepath.Join(h.dir, name)
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", cacheControl)
	http.ServeFile(w, r, path)
}
