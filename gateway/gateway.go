package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	authpb "filevault/proto/auth"
	filepb "filevault/proto/file"
	versionpb "filevault/proto/version"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Gateway struct {
	authClient    authpb.AuthServiceClient
	fileClient    filepb.FileServiceClient
	versionClient versionpb.VersionServiceClient
}

func (gw *Gateway) setupRoutes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/auth/register", gw.handleRegister)
	mux.HandleFunc("/api/auth/login", gw.handleLogin)
	mux.HandleFunc("/api/files/upload", gw.authMiddleware(gw.handleUpload))
	mux.HandleFunc("/api/files/", gw.authMiddleware(gw.handleFiles))

	return mux
}

// handleRegister — POST /api/auth/register
func (gw *Gateway) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	resp, err := gw.authClient.Register(context.Background(), &authpb.RegisterRequest{
		Username: req.Username,
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"user_id": resp.UserId,
		"message": resp.Message,
	})
}

// handleLogin — POST /api/auth/login
func (gw *Gateway) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	resp, err := gw.authClient.Login(context.Background(), &authpb.LoginRequest{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"access_token":  resp.AccessToken,
		"refresh_token": resp.RefreshToken,
		"user_id":       resp.UserId,
	})
}

// handleUpload — POST /api/files/upload
func (gw *Gateway) handleUpload(w http.ResponseWriter, r *http.Request, userID string) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// Лимит размера запроса 100MB
	r.Body = http.MaxBytesReader(w, r.Body, 100<<20)

	if err := r.ParseMultipartForm(100 << 20); err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "file too large or invalid multipart form")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing file")
		return
	}
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read file")
		return
	}

	resp, err := gw.fileClient.UploadFile(context.Background(), &filepb.UploadRequest{
		Filename: header.Filename,
		Content:  content,
		UserId:   userID,
		Comment:  r.FormValue("comment"),
	})
	if err != nil {
		handleGRPCError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"file_id":      resp.FileId,
		"version":      resp.Version,
		"file_hash":    resp.FileHash,
		"status":       resp.Status,
		"message":      resp.Message,
		"duplicate_of": resp.DuplicateOf,
	})
}

// handleFiles — GET/DELETE /api/files/:id и GET /api/files/:id/history
func (gw *Gateway) handleFiles(w http.ResponseWriter, r *http.Request, userID string) {
	path := strings.TrimPrefix(r.URL.Path, "/api/files/")
	parts := strings.Split(path, "/")
	fileID := parts[0]

	// Список файлов
	if path == "" && r.Method == http.MethodGet {
		gw.handleListFiles(w, r, userID)
		return
	}

	if len(parts) == 2 && parts[1] == "history" {
		gw.handleGetHistory(w, r, fileID, userID)
		return
	}

	if len(parts) == 2 && parts[1] == "revert" && r.Method == http.MethodPost {
		gw.handleRevert(w, r, fileID, userID)
		return
	}

	switch r.Method {
	case http.MethodGet:
		gw.handleGetFile(w, r, fileID, userID)
	case http.MethodDelete:
		gw.handleDeleteFile(w, r, fileID, userID)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (gw *Gateway) handleListFiles(w http.ResponseWriter, r *http.Request, userID string) {
	resp, err := gw.fileClient.ListFiles(context.Background(), &filepb.ListFilesRequest{
		UserId: userID,
	})
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (gw *Gateway) handleGetFile(w http.ResponseWriter, r *http.Request, fileID, userID string) {
	resp, err := gw.fileClient.GetFile(context.Background(), &filepb.GetFileRequest{
		FileId: fileID,
		UserId: userID,
	})
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"file_id":  resp.FileId,
		"filename": resp.Filename,
		"content":  string(resp.Content),
		"version":  resp.Version,
	})
}

func (gw *Gateway) handleDeleteFile(w http.ResponseWriter, r *http.Request, fileID, userID string) {
	resp, err := gw.fileClient.DeleteFile(context.Background(), &filepb.DeleteFileRequest{
		FileId: fileID,
		UserId: userID,
	})
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": resp.Success,
		"message": resp.Message,
	})
}

func (gw *Gateway) handleGetHistory(w http.ResponseWriter, r *http.Request, fileID, userID string) {
	resp, err := gw.versionClient.GetHistory(context.Background(), &versionpb.GetHistoryRequest{
		FileId: fileID,
		UserId: userID,
	})
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// authMiddleware — проверка JWT токена
func (gw *Gateway) authMiddleware(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "" {
			writeError(w, http.StatusUnauthorized, "missing token")
			return
		}
		resp, err := gw.authClient.ValidateToken(context.Background(), &authpb.ValidateRequest{
			Token: token,
		})
		if err != nil || !resp.Valid {
			writeError(w, http.StatusUnauthorized, "invalid token")
			return
		}
		next(w, r, resp.UserId)
	}
}

// helpers
func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func handleGRPCError(w http.ResponseWriter, err error) {
	st, _ := status.FromError(err)
	switch st.Code() {
	case codes.NotFound:
		writeError(w, http.StatusNotFound, st.Message())
	case codes.AlreadyExists:
		writeError(w, http.StatusConflict, st.Message())
	case codes.Unauthenticated:
		writeError(w, http.StatusUnauthorized, st.Message())
	default:
		writeError(w, http.StatusInternalServerError, st.Message())
	}
}

func (gw *Gateway) handleRevert(w http.ResponseWriter, r *http.Request, fileID, userID string) {
	var req struct {
		VersionNum int32 `json:"version_num"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	resp, err := gw.versionClient.RevertToVersion(context.Background(), &versionpb.RevertRequest{
		FileId:     fileID,
		VersionNum: req.VersionNum,
		UserId:     userID,
	})
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
