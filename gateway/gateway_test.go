package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newGateway() *Gateway {
	return &Gateway{
		authClient:    &mockAuthClient{},
		fileClient:    &mockFileClient{},
		versionClient: &mockVersionClient{},
	}
}

// ── REGISTER ──

func TestRegister_Success(t *testing.T) {
	gw := newGateway()
	body, _ := json.Marshal(map[string]string{
		"username": "testuser", "email": "test@example.com", "password": "password123",
	})
	req := httptest.NewRequest("POST", "/api/v1/auth/register", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d", w.Code)
	}
	var resp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
	if resp["user_id"] == "" {
		t.Error("expected user_id")
	}
}

func TestRegister_InvalidJSON(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("POST", "/api/v1/auth/register", strings.NewReader("not-json"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestRegister_MethodNotAllowed(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("GET", "/api/v1/auth/register", nil)
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", w.Code)
	}
}

func TestLegacyAPIPath_DeprecatedAlias(t *testing.T) {
	gw := newGateway()
	body, _ := json.Marshal(map[string]string{
		"username": "legacyuser", "email": "legacy@example.com", "password": "password123",
	})
	req := httptest.NewRequest("POST", "/api/auth/register", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d", w.Code)
	}
	if w.Header().Get("Deprecation") != "true" {
		t.Error("expected deprecation header on legacy API path")
	}
}

// ── LOGIN ──

func TestLogin_Success(t *testing.T) {
	gw := newGateway()
	body, _ := json.Marshal(map[string]string{
		"email": "test@example.com", "password": "password123",
	})
	req := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	var resp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
	if resp["access_token"] == "" {
		t.Error("expected access_token")
	}
}

func TestLogin_InvalidJSON(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader("{broken"))
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

// ── AUTH MIDDLEWARE ──

func TestAuthMiddleware_NoToken(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("GET", "/api/v1/files/some-id", nil)
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestAuthMiddleware_InvalidToken(t *testing.T) {
	gw := &Gateway{
		authClient:    &mockAuthClient{invalid: true},
		fileClient:    &mockFileClient{},
		versionClient: &mockVersionClient{},
	}
	req := httptest.NewRequest("GET", "/api/v1/files/some-id", nil)
	req.Header.Set("Authorization", "Bearer bad-token")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

// ── FILES ──

func TestUpload_Unauthorized(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("POST", "/api/v1/files/upload", nil)
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestUpload_Success(t *testing.T) {
	gw := newGateway()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, _ := writer.CreateFormFile("file", "test.txt")
	io.Copy(part, strings.NewReader("file content"))
	writer.WriteField("comment", "test upload")
	writer.Close()

	req := httptest.NewRequest("POST", "/api/v1/files/upload", body)
	req.Header.Set("Authorization", "Bearer valid-token")
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d", w.Code)
	}
}

func TestUpload_MissingFile(t *testing.T) {
	gw := newGateway()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	writer.WriteField("comment", "no file")
	writer.Close()

	req := httptest.NewRequest("POST", "/api/v1/files/upload", body)
	req.Header.Set("Authorization", "Bearer valid-token")
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestGetFile_Success(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("GET", "/api/v1/files/file-id", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestGetFile_NotFound(t *testing.T) {
	gw := &Gateway{
		authClient:    &mockAuthClient{},
		fileClient:    &mockFileClient{notFound: true},
		versionClient: &mockVersionClient{},
	}
	req := httptest.NewRequest("GET", "/api/v1/files/nonexistent", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestDeleteFile_Success(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("DELETE", "/api/v1/files/file-id", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestListFiles_Success(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("GET", "/api/v1/files/", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

// ── HISTORY & REVERT ──

func TestGetHistory_Success(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("GET", "/api/v1/files/file-id/history", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestRevert_Success(t *testing.T) {
	gw := newGateway()
	body, _ := json.Marshal(map[string]int{"version_num": 1})
	req := httptest.NewRequest("POST", "/api/v1/files/file-id/revert", bytes.NewBuffer(body))
	req.Header.Set("Authorization", "Bearer valid-token")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}
