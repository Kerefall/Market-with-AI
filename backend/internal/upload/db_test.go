package upload

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestUploadStoredInDatabase(t *testing.T) {
	dbURL := os.Getenv("PAYMENT_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("PAYMENT_TEST_DATABASE_URL не задан")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("upload_fixture_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	cfg, _ := pgxpool.ParseConfig(dbURL)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sql, err := os.ReadFile(filepath.Join("..", "..", "migrations", "0013_uploads.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, string(sql)+"; ALTER TABLE uploads ADD COLUMN user_id BIGINT"); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	h := &Handler{pool: pool, dir: dir}
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "photo.png")
	fw.Write(img.Bytes())
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/uploads", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.Create(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var out map[string]string
	json.Unmarshal(rec.Body.Bytes(), &out)
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatal("при подключённой базе файл не должен писаться на диск")
	}

	router := chi.NewRouter()
	router.Get("/api/uploads/{name}", h.Get)
	get := func(url string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		return rec
	}
	if rec := get(out["url"]); rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), img.Bytes()) || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("чтение из базы: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	// Старый файл с диска по-прежнему отдаётся.
	legacy := "0123456789abcdef0123456789abcdef.png"
	os.WriteFile(filepath.Join(dir, legacy), img.Bytes(), 0644)
	if rec := get("/api/uploads/" + legacy); rec.Code != 200 {
		t.Fatalf("старый файл с диска: %d", rec.Code)
	}
	if rec := get("/api/uploads/ffffffffffffffffffffffffffffffff.png"); rec.Code != 404 {
		t.Fatalf("несуществующий файл: %d", rec.Code)
	}
}
