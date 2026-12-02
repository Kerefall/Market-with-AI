package upload

import (
	"crypto/rand"
	"encoding/hex"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"shopai/internal/httpx"
)

type Handler struct{ dir string }

func NewHandler() *Handler {
	dir := os.Getenv("UPLOAD_DIR")
	if dir == "" {
		dir = "uploads"
	}
	return &Handler{dir: dir}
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
	ext := map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp"}[http.DetectContentType(data)]
	if ext == "" {
		httpx.Error(w, 400, "unsupported image type")
		return
	}
	if err = os.MkdirAll(h.dir, 0755); err != nil {
		httpx.Internal(w, err)
		return
	}
	token := make([]byte, 16)
	if _, err = rand.Read(token); err != nil {
		httpx.Internal(w, err)
		return
	}
	name := hex.EncodeToString(token) + "." + ext
	if err = os.WriteFile(filepath.Join(h.dir, name), data, 0644); err != nil {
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
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, filepath.Join(h.dir, name))
}
