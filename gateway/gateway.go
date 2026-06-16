package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	authpb "filevault/proto/auth"
	conflictpb "filevault/proto/conflict"
	filepb "filevault/proto/file"
	permpb "filevault/proto/permission"
	teampb "filevault/proto/team"
	versionpb "filevault/proto/version"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	apiV1Prefix     = "/api/v1"
	legacyAPIPrefix = "/api"
)

type Gateway struct {
	authClient       authpb.AuthServiceClient
	fileClient       filepb.FileServiceClient
	versionClient    versionpb.VersionServiceClient
	teamClient       teampb.TeamServiceClient
	permissionClient permpb.PermissionServiceClient
	conflictClient   conflictpb.ConflictServiceClient // ← ДОБАВЬ
}

func (gw *Gateway) setupRoutes() http.Handler {
	mux := http.NewServeMux()

	apiMux := http.NewServeMux()
	gw.registerAPIV1Routes(apiMux)

	mux.Handle(apiV1Prefix+"/", apiMux)
	mux.HandleFunc(legacyAPIPrefix+"/", gw.handleLegacyAPI(apiMux))

	return mux
}

func (gw *Gateway) registerAPIV1Routes(mux *http.ServeMux) {
	mux.HandleFunc(apiV1Prefix+"/auth/register", gw.handleRegister)
	mux.HandleFunc(apiV1Prefix+"/auth/login", gw.handleLogin)
	mux.HandleFunc(apiV1Prefix+"/files/upload", gw.authMiddleware(gw.handleUpload))
	mux.HandleFunc(apiV1Prefix+"/files/", gw.authMiddleware(gw.handleFiles))
	mux.HandleFunc(apiV1Prefix+"/teams/", gw.authMiddleware(gw.handleTeams))
	mux.HandleFunc(apiV1Prefix+"/teams", gw.authMiddleware(gw.handleTeams))
	mux.HandleFunc(apiV1Prefix+"/permissions/", gw.authMiddleware(gw.handlePermissions))
	mux.HandleFunc(apiV1Prefix+"/permissions", gw.authMiddleware(gw.handlePermissions))
	mux.HandleFunc(apiV1Prefix+"/conflicts/", gw.authMiddleware(gw.handleConflicts))
	mux.HandleFunc(apiV1Prefix+"/conflicts", gw.authMiddleware(gw.handleConflicts))
	mux.HandleFunc(apiV1Prefix+"/users/search", gw.authMiddleware(gw.handleSearchUsers))
}

func (gw *Gateway) handleLegacyAPI(apiMux *http.ServeMux) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, apiV1Prefix+"/") {
			apiMux.ServeHTTP(w, r)
			return
		}

		w.Header().Set("Deprecation", "true")
		w.Header().Set("Link", "<"+apiV1Prefix+">; rel=\"successor-version\"")

		rewritten := r.Clone(r.Context())
		rewritten.URL.Path = apiV1Prefix + strings.TrimPrefix(r.URL.Path, legacyAPIPrefix)
		apiMux.ServeHTTP(w, rewritten)
	}
}

// handleRegister — POST /api/v1/auth/register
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

// handleLogin — POST /api/v1/auth/login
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

// handleUpload — POST /api/v1/files/upload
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

	basedOnStr := r.FormValue("based_on_version")
	var basedOn int32
	if basedOnStr != "" {
		if n, err := strconv.Atoi(basedOnStr); err == nil {
			basedOn = int32(n)
		}
	}

	resp, err := gw.uploadFileStream(context.Background(), &filepb.UploadMetadata{
		Filename:       header.Filename,
		UserId:         userID,
		Comment:        r.FormValue("comment"),
		BasedOnVersion: basedOn,
	}, content)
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
		"conflict_id":  resp.ConflictId,
	})
}

// handleFiles — GET/DELETE /api/v1/files/:id и GET /api/v1/files/:id/history
func (gw *Gateway) handleFiles(w http.ResponseWriter, r *http.Request, userID string) {
	path := strings.TrimPrefix(r.URL.Path, apiV1Prefix+"/files/")
	parts := strings.Split(path, "/")
	fileID := parts[0]

	// Список расшаренных файлов
	if path == "shared" && r.Method == http.MethodGet {
		gw.handleListSharedFiles(w, r, userID)
		return
	}

	// Список файлов
	if path == "" && r.Method == http.MethodGet {
		gw.handleListFiles(w, r, userID)
		return
	}

	if len(parts) == 2 && parts[1] == "history" {
		gw.handleGetHistory(w, r, fileID, userID)
		return
	}

	if len(parts) == 2 && parts[1] == "compare" && r.Method == http.MethodGet {
		gw.handleCompareVersions(w, r, fileID, userID)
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

func (gw *Gateway) handleCompareVersions(w http.ResponseWriter, r *http.Request, fileID, userID string) {
	q := r.URL.Query()
	vA, _ := strconv.Atoi(q.Get("version_a"))
	vB, _ := strconv.Atoi(q.Get("version_b"))
	if vA <= 0 || vB <= 0 {
		writeError(w, http.StatusBadRequest, "version_a and version_b query params required")
		return
	}
	resp, err := gw.versionClient.CompareVersions(context.Background(), &versionpb.CompareRequest{
		FileId:   fileID,
		VersionA: int32(vA),
		VersionB: int32(vB),
	})
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"diff": resp.Diff})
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
	st, ok := status.FromError(err)
	if !ok {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	var httpCode int
	switch st.Code() {
	case codes.InvalidArgument:
		httpCode = http.StatusBadRequest // 400
	case codes.Unauthenticated:
		httpCode = http.StatusUnauthorized // 401
	case codes.PermissionDenied:
		httpCode = http.StatusForbidden // 403
	case codes.NotFound:
		httpCode = http.StatusNotFound // 404
	case codes.AlreadyExists:
		httpCode = http.StatusConflict // 409
	case codes.ResourceExhausted:
		httpCode = http.StatusTooManyRequests // 429
	case codes.Unavailable:
		httpCode = http.StatusServiceUnavailable // 503
	default:
		httpCode = http.StatusInternalServerError // 500
	}

	writeError(w, httpCode, st.Message())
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

func (gw *Gateway) handleTeams(w http.ResponseWriter, r *http.Request, userID string) {
	path := strings.TrimPrefix(r.URL.Path, apiV1Prefix+"/teams")
	path = strings.TrimPrefix(path, "/")
	parts := strings.Split(path, "/")

	switch {
	// POST /api/teams — create team
	case r.Method == http.MethodPost && (path == "" || path == "/"):
		var body struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid json")
			return
		}
		resp, err := gw.teamClient.CreateTeam(context.Background(), &teampb.CreateTeamRequest{
			Name: body.Name, Description: body.Description, UserId: userID,
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, resp.Team)

	// GET /api/teams — list user teams
	case r.Method == http.MethodGet && (path == "" || path == "/"):
		resp, err := gw.teamClient.ListUserTeams(context.Background(), &teampb.ListUserTeamsRequest{
			UserId: userID,
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp.Teams)

	// GET /api/teams/{id} — get team
	case r.Method == http.MethodGet && len(parts) == 1:
		resp, err := gw.teamClient.GetTeam(context.Background(), &teampb.GetTeamRequest{
			TeamId: parts[0], UserId: userID,
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp.Team)

	// GET /api/teams/{id}/members
	case r.Method == http.MethodGet && len(parts) == 2 && parts[1] == "members":
		resp, err := gw.teamClient.ListTeamMembers(context.Background(), &teampb.ListTeamMembersRequest{
			TeamId: parts[0], UserId: userID,
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp.Members)

	// POST /api/teams/{id}/members — add member
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "members":
		var body struct {
			MemberId string `json:"member_id"`
			Role     string `json:"role"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid json")
			return
		}
		resp, err := gw.teamClient.AddMember(context.Background(), &teampb.AddMemberRequest{
			TeamId: parts[0], UserId: userID, MemberId: body.MemberId, Role: body.Role,
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)

	// DELETE /api/teams/{id}/members/{memberId}
	case r.Method == http.MethodDelete && len(parts) == 3 && parts[1] == "members":
		resp, err := gw.teamClient.RemoveMember(context.Background(), &teampb.RemoveMemberRequest{
			TeamId: parts[0], UserId: userID, MemberId: parts[2],
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)

	// PUT /api/teams/{id}/members/{memberId}/role
	case r.Method == http.MethodPut && len(parts) == 4 && parts[1] == "members" && parts[3] == "role":
		var body struct {
			NewRole string `json:"new_role"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid json")
			return
		}
		resp, err := gw.teamClient.UpdateMemberRole(context.Background(), &teampb.UpdateMemberRoleRequest{
			TeamId: parts[0], UserId: userID, MemberId: parts[2], NewRole: body.NewRole,
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)

	default:
		writeError(w, http.StatusNotFound, "route not found")
	}
}

func (gw *Gateway) handlePermissions(w http.ResponseWriter, r *http.Request, userID string) {
	path := strings.TrimPrefix(r.URL.Path, apiV1Prefix+"/permissions")
	path = strings.TrimPrefix(path, "/")
	parts := strings.Split(path, "/")

	switch {
	// POST /api/permissions — grant
	case r.Method == http.MethodPost && (path == "" || path == "/"):
		var body struct {
			UserId       string `json:"user_id"`
			ResourceId   string `json:"resource_id"`
			ResourceType string `json:"resource_type"`
			CanRead      bool   `json:"can_read"`
			CanWrite     bool   `json:"can_write"`
			CanDelete    bool   `json:"can_delete"`
			CanShare     bool   `json:"can_share"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid json")
			return
		}
		resp, err := gw.permissionClient.GrantPermission(context.Background(), &permpb.GrantPermissionRequest{
			UserId:       body.UserId,
			ResourceId:   body.ResourceId,
			ResourceType: body.ResourceType,
			Perms: &permpb.Perms{
				CanRead: body.CanRead, CanWrite: body.CanWrite,
				CanDelete: body.CanDelete, CanShare: body.CanShare,
			},
			GrantedBy: userID,
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, resp)

	// GET /api/permissions/me — список моих прав
	case r.Method == http.MethodGet && path == "me":
		resp, err := gw.permissionClient.ListUserPermissions(context.Background(), &permpb.ListUserPermissionsRequest{
			UserId: userID,
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp.Permissions)

	// GET /api/permissions/resource/{id} — кто имеет доступ к ресурсу
	case r.Method == http.MethodGet && len(parts) == 2 && parts[0] == "resource":
		resp, err := gw.permissionClient.ListResourcePermissions(context.Background(), &permpb.ListResourcePermissionsRequest{
			ResourceId:  parts[1],
			RequesterId: userID,
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp.Permissions)

	// GET /api/permissions/check?resource={id}&action={read|write|delete|share}
	case r.Method == http.MethodGet && path == "check":
		q := r.URL.Query()
		resp, err := gw.permissionClient.CheckPermission(context.Background(), &permpb.CheckPermissionRequest{
			UserId:     userID,
			ResourceId: q.Get("resource"),
			Action:     q.Get("action"),
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"allowed": resp.Allowed})

	// PUT /api/permissions — update
	case r.Method == http.MethodPut && (path == "" || path == "/"):
		var body struct {
			UserId     string `json:"user_id"`
			ResourceId string `json:"resource_id"`
			CanRead    bool   `json:"can_read"`
			CanWrite   bool   `json:"can_write"`
			CanDelete  bool   `json:"can_delete"`
			CanShare   bool   `json:"can_share"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid json")
			return
		}
		resp, err := gw.permissionClient.UpdatePermission(context.Background(), &permpb.UpdatePermissionRequest{
			UserId:     body.UserId,
			ResourceId: body.ResourceId,
			Perms: &permpb.Perms{
				CanRead: body.CanRead, CanWrite: body.CanWrite,
				CanDelete: body.CanDelete, CanShare: body.CanShare,
			},
			UpdatedBy: userID,
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)

	// DELETE /api/permissions?user={id}&resource={id}
	case r.Method == http.MethodDelete && (path == "" || path == "/"):
		q := r.URL.Query()
		resp, err := gw.permissionClient.RevokePermission(context.Background(), &permpb.RevokePermissionRequest{
			UserId:     q.Get("user"),
			ResourceId: q.Get("resource"),
			RevokedBy:  userID,
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)

	default:
		writeError(w, http.StatusNotFound, "route not found")
	}
}

func (gw *Gateway) handleConflicts(w http.ResponseWriter, r *http.Request, userID string) {
	path := strings.TrimPrefix(r.URL.Path, apiV1Prefix+"/conflicts")
	path = strings.TrimPrefix(path, "/")
	parts := strings.Split(path, "/")

	switch {
	// GET /api/conflicts — мои конфликты (опционально ?status=detected)
	case r.Method == http.MethodGet && (path == "" || path == "/"):
		resp, err := gw.conflictClient.ListUserConflicts(context.Background(), &conflictpb.ListUserConflictsRequest{
			UserId: userID,
			Status: r.URL.Query().Get("status"),
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp.Conflicts)

	// GET /api/conflicts/{id}
	case r.Method == http.MethodGet && len(parts) == 1:
		resp, err := gw.conflictClient.GetConflict(context.Background(), &conflictpb.GetConflictRequest{
			ConflictId: parts[0],
			UserId:     userID,
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"conflict": resp.Conflict,
			"content":  string(resp.ConflictingContent),
		})

	// POST /api/conflicts/{id}/resolve
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "resolve":
		var body struct {
			Resolution    string `json:"resolution"`
			MergedContent string `json:"merged_content"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid json")
			return
		}
		resp, err := gw.conflictClient.ResolveConflict(context.Background(), &conflictpb.ResolveConflictRequest{
			ConflictId:    parts[0],
			UserId:        userID,
			Resolution:    body.Resolution,
			MergedContent: []byte(body.MergedContent),
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)

	// POST /api/conflicts/{id}/abandon
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "abandon":
		resp, err := gw.conflictClient.AbandonConflict(context.Background(), &conflictpb.AbandonConflictRequest{
			ConflictId: parts[0],
			UserId:     userID,
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)

	// GET /api/conflicts/file/{fileId}
	case r.Method == http.MethodGet && len(parts) == 2 && parts[0] == "file":
		resp, err := gw.conflictClient.ListFileConflicts(context.Background(), &conflictpb.ListFileConflictsRequest{
			FileId: parts[1],
			UserId: userID,
		})
		if err != nil {
			handleGRPCError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp.Conflicts)

	default:
		writeError(w, http.StatusNotFound, "route not found")
	}
}

func (gw *Gateway) handleSearchUsers(w http.ResponseWriter, r *http.Request, userID string) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query().Get("q")
	if q == "" {
		writeError(w, http.StatusBadRequest, "query required")
		return
	}

	resp, err := gw.authClient.SearchUsers(context.Background(), &authpb.SearchUsersRequest{
		Query: q,
		Limit: 10,
	})
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp.Users)
}

func (gw *Gateway) handleListSharedFiles(w http.ResponseWriter, r *http.Request, userID string) {
	resp, err := gw.fileClient.ListSharedFiles(context.Background(), &filepb.ListSharedFilesRequest{
		UserId: userID,
	})
	if err != nil {
		handleGRPCError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
