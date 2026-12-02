package upload

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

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
	token := make([]byte, 16)
	if _, err = rand.Read(token); err != nil {
		httpx.Internal(w, err)
		return
	}
	name := hex.EncodeToString(token) + "." + ext
	if h.pool != nil {
		_, err = h.pool.Exec(r.Context(), "INSERT INTO uploads (name, content_type, data) VALUES ($1, $2, $3)", name, contentType, data)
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
	// Имя файла случайное и неизменяемое, поэтому кешировать можно долго.
	w.Header().Set("Cache-Control", "public, max-age=86400")
	if h.pool != nil {
		var contentType string
		var data []byte
		var created time.Time
		err := h.pool.QueryRow(r.Context(), "SELECT content_type, data, created_at FROM uploads WHERE name = $1", name).Scan(&contentType, &data, &created)
		if err == nil {
			w.Header().Set("Content-Type", contentType)
			http.ServeContent(w, r, name, created, bytes.NewReader(data))
			return
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			httpx.Internal(w, err)
			return
		}
	}
	// Файлы, загруженные до переноса изображений в базу.
	http.ServeFile(w, r, filepath.Join(h.dir, name))
}
