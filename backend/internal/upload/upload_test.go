package upload

import (
	"bytes"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestImageUploadAndRead(t *testing.T) {
	handler := &Handler{dir: t.TempDir()}
	var imageData bytes.Buffer
	if err := png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "photo.png")
	if err != nil {
		t.Fatal(err)
	}
	file.Write(imageData.Bytes())
	writer.Close()
	request := httptest.NewRequest(http.MethodPost, "/api/uploads", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	handler.Create(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", response.Code, response.Body.String())
	}
	var result map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	router.Get("/api/uploads/{name}", handler.Get)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, result["url"], nil))
	if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), imageData.Bytes()) {
		t.Fatalf("read: %d", response.Code)
	}
}

func TestRejectsNonImage(t *testing.T) {
	handler := &Handler{dir: t.TempDir()}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, _ := writer.CreateFormFile("file", "fake.png")
	file.Write([]byte("<script>alert(1)</script>"))
	writer.Close()
	request := httptest.NewRequest(http.MethodPost, "/api/uploads", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	handler.Create(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", response.Code)
	}
}
