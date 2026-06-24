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
		authClient:       &mockAuthClient{},
		fileClient:       &mockFileClient{},
		versionClient:    &mockVersionClient{},
		teamClient:       &mockTeamClient{},
		permissionClient: &mockPermissionClient{},
		conflictClient:   &mockConflictClient{},
	}
}

// ── REGISTER ──

func TestRegister_Success(t *testing.T) {
	gw := newGateway()
	body, _ := json.Marshal(map[string]string{
		"username": "testuser", "email": "test@example.com", "password": "password123",
	})
	req := httptest.NewRequest("POST", "/api/auth/register", bytes.NewBuffer(body))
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
	req := httptest.NewRequest("POST", "/api/auth/register", strings.NewReader("not-json"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestRegister_MethodNotAllowed(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("GET", "/api/auth/register", nil)
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", w.Code)
	}
}

// ── LOGIN ──

func TestLogin_Success(t *testing.T) {
	gw := newGateway()
	body, _ := json.Marshal(map[string]string{
		"email": "test@example.com", "password": "password123",
	})
	req := httptest.NewRequest("POST", "/api/auth/login", bytes.NewBuffer(body))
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
	req := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader("{broken"))
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

// ── AUTH MIDDLEWARE ──

func TestAuthMiddleware_NoToken(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("GET", "/api/files/some-id", nil)
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestAuthMiddleware_InvalidToken(t *testing.T) {
	gw := &Gateway{
		authClient:       &mockAuthClient{invalid: true},
		fileClient:       &mockFileClient{},
		versionClient:    &mockVersionClient{},
		teamClient:       &mockTeamClient{},
		permissionClient: &mockPermissionClient{},
		conflictClient:   &mockConflictClient{},
	}
	req := httptest.NewRequest("GET", "/api/files/some-id", nil)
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
	req := httptest.NewRequest("POST", "/api/files/upload", nil)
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

	req := httptest.NewRequest("POST", "/api/files/upload", body)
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

	req := httptest.NewRequest("POST", "/api/files/upload", body)
	req.Header.Set("Authorization", "Bearer valid-token")
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestGetFile_NotFound(t *testing.T) {
	gw := &Gateway{
		authClient:       &mockAuthClient{},
		fileClient:       &mockFileClient{notFound: true},
		versionClient:    &mockVersionClient{},
		teamClient:       &mockTeamClient{},
		permissionClient: &mockPermissionClient{},
		conflictClient:   &mockConflictClient{},
	}
	req := httptest.NewRequest("GET", "/api/files/nonexistent", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

// AuthenticatedRoutes — один тест вместо четырёх одинаковых
func TestAuthenticatedRoutes_Return200(t *testing.T) {
	tests := []struct {
		name string
		method string
		path string
		body interface{}
	}{
		{"GET /api/files/file-id", "GET", "/api/files/file-id", nil},
		{"DELETE /api/files/file-id", "DELETE", "/api/files/file-id", nil},
		{"GET /api/files/", "GET", "/api/files/", nil},
		{"GET /api/files/file-id/history", "GET", "/api/files/file-id/history", nil},
	}
	gw := newGateway()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var req *http.Request
			if tt.body != nil {
				b, _ := json.Marshal(tt.body)
				req = httptest.NewRequest(tt.method, tt.path, bytes.NewBuffer(b))
				req.Header.Set("Content-Type", "application/json")
			} else {
				req = httptest.NewRequest(tt.method, tt.path, nil)
			}
			req.Header.Set("Authorization", "Bearer valid-token")
			w := httptest.NewRecorder()
			gw.setupRoutes().ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Errorf("expected 200, got %d", w.Code)
			}
		})
	}
}

// ── HISTORY & REVERT ──

func TestGetHistory_Success(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("GET", "/api/files/file-id/history", nil)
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
	req := httptest.NewRequest("POST", "/api/files/file-id/revert", bytes.NewBuffer(body))
	req.Header.Set("Authorization", "Bearer valid-token")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

// ── SEARCH USERS ──

func TestSearchUsers_Success(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("GET", "/api/users/search?q=test", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	var users []map[string]interface{}
	json.NewDecoder(w.Body).Decode(&users)
	if len(users) != 2 {
		t.Errorf("expected 2 users, got %d", len(users))
	}
}

func TestSearchUsers_EmptyQuery(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("GET", "/api/users/search", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestSearchUsers_Unauthenticated(t *testing.T) {
	gw := newGateway()
	req := httptest.NewRequest("GET", "/api/users/search?q=test", nil)
	w := httptest.NewRecorder()
	gw.setupRoutes().ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}
