package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRegisterEndpoint(t *testing.T) {
	gw := &Gateway{
		authClient:    &mockAuthClient{},
		fileClient:    &mockFileClient{},
		versionClient: &mockVersionClient{},
	}
	router := gw.setupRoutes()

	body := map[string]string{
		"username": "testuser",
		"email":    "test@example.com",
		"password": "password123",
	}
	b, _ := json.Marshal(body)

	req := httptest.NewRequest("POST", "/api/auth/register", bytes.NewBuffer(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d", w.Code)
	}

	var resp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
	if resp["user_id"] == "" {
		t.Error("expected user_id in response")
	}
}

func TestLoginEndpoint(t *testing.T) {
	gw := &Gateway{
		authClient:    &mockAuthClient{},
		fileClient:    &mockFileClient{},
		versionClient: &mockVersionClient{},
	}
	router := gw.setupRoutes()

	body := map[string]string{
		"email":    "test@example.com",
		"password": "password123",
	}
	b, _ := json.Marshal(body)

	req := httptest.NewRequest("POST", "/api/auth/login", bytes.NewBuffer(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var resp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
	if resp["access_token"] == "" {
		t.Error("expected access_token in response")
	}
}

func TestUploadEndpoint_Unauthorized(t *testing.T) {
	gw := &Gateway{
		authClient:    &mockAuthClient{},
		fileClient:    &mockFileClient{},
		versionClient: &mockVersionClient{},
	}
	router := gw.setupRoutes()

	req := httptest.NewRequest("POST", "/api/files/upload", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestGetFileEndpoint_NotFound(t *testing.T) {
	gw := &Gateway{
		authClient:    &mockAuthClient{},
		fileClient:    &mockFileClient{notFound: true},
		versionClient: &mockVersionClient{},
	}
	router := gw.setupRoutes()

	req := httptest.NewRequest("GET", "/api/files/nonexistent-id", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}
