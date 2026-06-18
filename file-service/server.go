package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	pb "filevault/proto/file"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fileServer struct {
	pb.UnimplementedFileServiceServer
	db          *sql.DB
	storageRoot string
	audit       *AuditClient
	conflict    *ConflictClient
}

// UploadFile — загрузка файла с транзакционностью + 4-case логикой
func (s *fileServer) UploadFile(ctx context.Context, req *pb.UploadRequest) (*pb.UploadResponse, error) {

	hash := sha256.Sum256(req.Content)
	fileHash := hex.EncodeToString(hash[:])

	// 0.6 — Team membership check
	if req.TeamId != "" {
		var role string
		err := s.db.QueryRowContext(ctx,
			`SELECT role FROM team_members WHERE team_id = $1 AND user_id = $2`,
			req.TeamId, req.UserId,
		).Scan(&role)
		if err == sql.ErrNoRows {
			return nil, status.Error(codes.PermissionDenied, "not a member of the specified team")
		}
		if err != nil {
			return nil, status.Error(codes.Internal, "db error checking team membership")
		}
		if role != "admin" && role != "editor" {
			return nil, status.Error(codes.PermissionDenied, "viewer role cannot upload files")
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to begin transaction")
	}

	var savedFilePath string
	var fileWasSaved bool
	var commitOK bool

	defer func() {
		if !commitOK {
			_ = tx.Rollback()
			if fileWasSaved {
				_ = os.Remove(savedFilePath)
			}
		}
	}()

	lockKey := advisoryLockKey(req.UserId, req.Filename)
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", lockKey); err != nil {
		return nil, status.Error(codes.Internal, "failed to acquire lock")
	}

	var existingPath, existingHash string
	hashErr := tx.QueryRowContext(ctx,
		"SELECT file_path, file_hash FROM file_versions WHERE file_hash = $1 LIMIT 1",
		fileHash,
	).Scan(&existingPath, &existingHash)
	hashExists := hashErr == nil

	// 1.3 — если клиент явно указал file_id (Update file flow), используем его напрямую.
	// Это критично когда у user-а несколько файлов с одним именем (personal + shared).
	var fileID, fileOwnerID string
	var nameErr error
	if req.FileId != "" {
		if err := s.checkFileAccess(ctx, req.FileId, req.UserId, true); err != nil {
			return nil, err
		}
		err = tx.QueryRowContext(ctx,
			`SELECT id, owner_id FROM files WHERE id = $1 AND is_deleted = false`,
			req.FileId,
		).Scan(&fileID, &fileOwnerID)
		if err == sql.ErrNoRows {
			return nil, status.Error(codes.NotFound, "file not found")
		}
		if err != nil {
			return nil, status.Error(codes.Internal, "db error")
		}
		nameErr = nil // marks "file found" path
	} else if req.TeamId != "" {
		// При upload в команду — приоритет: own → linked в эту команду → расшаренные с can_write
		nameErr = tx.QueryRowContext(ctx,
			`SELECT f.id, f.owner_id FROM files f
			 WHERE f.name = $1 AND f.is_deleted = false
			   AND (
			     f.owner_id = $2
			     OR EXISTS (
			       SELECT 1 FROM team_file_links tfl
			       WHERE tfl.file_id = f.id AND tfl.team_id = $3
			     )
			     OR EXISTS (
			       SELECT 1 FROM permissions p
			       WHERE p.resource_id = f.id AND p.user_id = $2
			         AND p.resource_type = 'file' AND p.can_write = true
			     )
			   )
			 ORDER BY (f.owner_id = $2) DESC, f.created_at ASC
			 LIMIT 1`,
			req.Filename, req.UserId, req.TeamId,
		).Scan(&fileID, &fileOwnerID)
	} else {
		// Personal upload — own или явно расшаренные с can_write
		nameErr = tx.QueryRowContext(ctx,
			`SELECT f.id, f.owner_id FROM files f
			 WHERE f.name = $1 AND f.is_deleted = false
			   AND (f.owner_id = $2 OR EXISTS (
			     SELECT 1 FROM permissions p
			     WHERE p.resource_id = f.id AND p.user_id = $2
			       AND p.resource_type = 'file' AND p.can_write = true
			   ))
			 ORDER BY (f.owner_id = $2) DESC
			 LIMIT 1`,
			req.Filename, req.UserId,
		).Scan(&fileID, &fileOwnerID)
	}
	nameExists := nameErr == nil
	_ = fileOwnerID

	if nameExists {
		var lastVersion int32
		var lastHash string
		err := tx.QueryRowContext(ctx,
			`SELECT version_num, file_hash FROM file_versions
			 WHERE file_id = $1
			 ORDER BY version_num DESC LIMIT 1`,
			fileID,
		).Scan(&lastVersion, &lastHash)
		if err != nil {
			return nil, status.Error(codes.Internal, "db error checking last version")
		}

		// CASE 1: same name + same hash → duplicate
		if lastHash == fileHash {
			s.audit.LogTx(ctx, tx, req.UserId, "upload_duplicate", fileID,
				`{"filename":"`+req.Filename+`"}`)
			// 1.1 — link to team if uploaded to team context
			if err := linkToTeam(ctx, tx, req.TeamId, fileID, req.UserId); err != nil {
				return nil, status.Error(codes.Internal, "failed to link file to team")
			}
			if err := tx.Commit(); err != nil {
				return nil, status.Error(codes.Internal, "commit failed")
			}
			commitOK = true
			return &pb.UploadResponse{
				FileId: fileID, Version: lastVersion, FileHash: fileHash,
				Status: "duplicate", Message: "file already exists with identical content",
			}, nil
		}

		// 0.2 — Проверка конфликта (FAIL CLOSED)
		if req.BasedOnVersion > 0 && req.BasedOnVersion < lastVersion {
			conflictID, err := s.conflict.Detect(ctx, fileID, req.UserId,
				req.BasedOnVersion, lastVersion, req.Content, fileHash)
			if err != nil {
				return nil, status.Errorf(codes.Unavailable,
					"conflict detection unavailable: %v (refusing to upload to prevent data loss)", err)
			}
			if conflictID != "" {
				s.audit.LogTx(ctx, tx, req.UserId, "upload_conflict", fileID,
					`{"filename":"`+req.Filename+`","conflict_id":"`+conflictID+`"}`)
				if err := tx.Commit(); err != nil {
					return nil, status.Error(codes.Internal, "commit failed")
				}
				commitOK = true
				return &pb.UploadResponse{
					FileId: fileID, Version: lastVersion, FileHash: fileHash,
					Status: "conflict", Message: "conflict detected, please resolve",
					ConflictId: conflictID,
				}, nil
			}
		}

		// CASE 2: same name + different hash → new version
		filePath, err := s.resolveFilePath(req.Content, fileHash, req.Filename, existingPath, hashExists)
		if err != nil {
			return nil, status.Error(codes.Internal, "failed to save file")
		}
		if !hashExists {
			savedFilePath = filePath
			fileWasSaved = true
		}

		newVersion := lastVersion + 1
		_, err = tx.ExecContext(ctx,
			`INSERT INTO file_versions (file_id, version_num, file_path, file_hash, size_bytes, uploaded_by, comment)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			fileID, newVersion, filePath, fileHash, int64(len(req.Content)),
			req.UserId, req.Comment,
		)
		if err != nil {
			return nil, status.Error(codes.Internal, "failed to create version")
		}

		s.audit.LogTx(ctx, tx, req.UserId, "upload_new_version", fileID,
			`{"filename":"`+req.Filename+`","version":`+itoa(int(newVersion))+`}`)
		if err := linkToTeam(ctx, tx, req.TeamId, fileID, req.UserId); err != nil {
			return nil, status.Error(codes.Internal, "failed to link file to team")
		}
		if err := tx.Commit(); err != nil {
			return nil, status.Error(codes.Internal, "commit failed")
		}
		commitOK = true

		return &pb.UploadResponse{
			FileId: fileID, Version: newVersion, FileHash: fileHash,
			Status: "new_version", Message: fmt.Sprintf("uploaded as version %d", newVersion),
		}, nil
	}

	// Файла с таким именем нет — создаём новый
	filePath, err := s.resolveFilePath(req.Content, fileHash, req.Filename, existingPath, hashExists)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to save file")
	}
	if !hashExists {
		savedFilePath = filePath
		fileWasSaved = true
	}

	duplicateOf := ""
	if hashExists {
		_ = tx.QueryRowContext(ctx,
			`SELECT f.name FROM files f
			 JOIN file_versions fv ON fv.file_id = f.id
			 WHERE fv.file_hash = $1 AND f.is_deleted = false
			 LIMIT 1`,
			fileHash,
		).Scan(&duplicateOf)
	}

	// Новый файл создаётся как personal (team_id остаётся NULL).
	err = tx.QueryRowContext(ctx,
		`INSERT INTO files (name, owner_id)
                 VALUES ($1, $2) RETURNING id`,
		req.Filename, req.UserId,
	).Scan(&fileID)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to create file record")
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO file_versions (file_id, version_num, file_path, file_hash, size_bytes, uploaded_by, comment)
                 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		fileID, 1, filePath, fileHash, int64(len(req.Content)),
		req.UserId, req.Comment,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to create version")
	}

	if err := linkToTeam(ctx, tx, req.TeamId, fileID, req.UserId); err != nil {
		return nil, status.Error(codes.Internal, "failed to link file to team")
	}

	// 0.7 — Аудит в транзакции
	if hashExists {
		s.audit.LogTx(ctx, tx, req.UserId, "upload_dedup", fileID,
			`{"filename":"`+req.Filename+`","duplicate_of":"`+duplicateOf+`"}`)
	} else {
		s.audit.LogTx(ctx, tx, req.UserId, "upload_created", fileID,
			`{"filename":"`+req.Filename+`"}`)
	}

	if err := tx.Commit(); err != nil {
		return nil, status.Error(codes.Internal, "commit failed")
	}
	commitOK = true

	if hashExists {
		return &pb.UploadResponse{
			FileId: fileID, Version: 1, FileHash: fileHash,
			Status: "content_exists", Message: "content identical to existing file",
			DuplicateOf: duplicateOf,
		}, nil
	}
	return &pb.UploadResponse{
		FileId: fileID, Version: 1, FileHash: fileHash,
		Status: "created", Message: "new file uploaded",
	}, nil
}

func advisoryLockKey(userID, filename string) int64 {
	h := sha256.Sum256([]byte(userID + "::" + filename))
	var k int64
	for i := 0; i < 8; i++ {
		k = (k << 8) | int64(h[i])
	}
	return k
}

// checkFileAccess — проверяет права user на файл.
// needWrite=false → достаточно read. needWrite=true → нужен write.
// Возвращает nil если доступ есть, иначе gRPC error.
func (s *fileServer) checkFileAccess(ctx context.Context, fileID, userID string, needWrite bool) error {
	var ownerID string
	var teamID sql.NullString
	var isDeleted bool
	err := s.db.QueryRowContext(ctx,
		`SELECT owner_id, team_id, is_deleted FROM files WHERE id = $1`,
		fileID,
	).Scan(&ownerID, &teamID, &isDeleted)
	if err == sql.ErrNoRows || (err == nil && isDeleted) {
		return status.Error(codes.NotFound, "file not found")
	}
	if err != nil {
		return status.Error(codes.Internal, "db error")
	}

	// Owner — full access
	if ownerID == userID {
		return nil
	}

	// Team-linked file — check membership in ANY team this file is linked to
	{
		var role string
		err := s.db.QueryRowContext(ctx,
			`SELECT tm.role
			 FROM team_file_links tfl
			 JOIN team_members tm ON tm.team_id = tfl.team_id
			 WHERE tfl.file_id = $1 AND tm.user_id = $2
			 ORDER BY CASE tm.role WHEN 'admin' THEN 0 WHEN 'editor' THEN 1 ELSE 2 END
			 LIMIT 1`,
			fileID, userID,
		).Scan(&role)
		if err == nil {
			if needWrite {
				if role == "admin" || role == "editor" {
					return nil
				}
				return status.Error(codes.PermissionDenied, "write access requires editor or admin role")
			}
			return nil
		}
		if err != sql.ErrNoRows {
			return status.Error(codes.Internal, "db error")
		}
		// fall through to permissions check
	}

	// Personal share via permissions
	var canRead, canWrite bool
	err = s.db.QueryRowContext(ctx,
		`SELECT can_read, can_write FROM permissions
		 WHERE resource_id = $1 AND user_id = $2 AND resource_type = 'file'`,
		fileID, userID,
	).Scan(&canRead, &canWrite)
	if err == sql.ErrNoRows {
		return status.Error(codes.PermissionDenied, "no access to this file")
	}
	if err != nil {
		return status.Error(codes.Internal, "db error")
	}
	if needWrite && !canWrite {
		return status.Error(codes.PermissionDenied, "write access denied")
	}
	if !canRead {
		return status.Error(codes.PermissionDenied, "read access denied")
	}
	return nil
}

func (s *fileServer) resolveFilePath(content []byte, hash, filename, existingPath string, hashExists bool) (string, error) {
	if hashExists {
		return existingPath, nil
	}
	return s.saveFile(content, hash, filename)
}

func (s *fileServer) GetFile(ctx context.Context, req *pb.GetFileRequest) (*pb.GetFileResponse, error) {
	var filename, filePath string
	var versionNum int32
	if err := s.checkFileAccess(ctx, req.FileId, req.UserId, false); err != nil {
		return nil, err
	}
	err := s.db.QueryRowContext(ctx,
		`SELECT f.name, fv.file_path, fv.version_num
		 FROM files f
		 JOIN file_versions fv ON fv.file_id = f.id
		 WHERE f.id = $1 AND f.is_deleted = false
		 ORDER BY fv.version_num DESC LIMIT 1`,
		req.FileId,
	).Scan(&filename, &filePath, &versionNum)
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "file not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}

	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to read file")
	}
	// 0.7 — non-tx outbox write (download — read op, не нужна атомарность с операцией)
	s.audit.Log(ctx, s.db, req.UserId, "download", req.FileId, `{"filename":"`+filename+`"}`)
	return &pb.GetFileResponse{
		FileId: req.FileId, Filename: filename, Content: content, Version: versionNum,
	}, nil
}

func (s *fileServer) DeleteFile(ctx context.Context, req *pb.DeleteFileRequest) (*pb.DeleteFileResponse, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to begin transaction")
	}
	var commitOK bool
	defer func() {
		if !commitOK {
			_ = tx.Rollback()
		}
	}()

	// owner OR team admin can delete
	result, err := tx.ExecContext(ctx,
		`UPDATE files SET is_deleted = true, updated_at = $1
		 WHERE id = $2 AND is_deleted = false
		   AND (
		     owner_id = $3
		     OR EXISTS (
		       SELECT 1 FROM team_members tm
		       WHERE tm.team_id = files.team_id AND tm.user_id = $3 AND tm.role = 'admin'
		     )
		   )`,
		time.Now(), req.FileId, req.UserId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return nil, status.Error(codes.NotFound, "file not found or not owner")
	}

	s.audit.LogTx(ctx, tx, req.UserId, "delete", req.FileId, "{}")

	if err := tx.Commit(); err != nil {
		return nil, status.Error(codes.Internal, "commit failed")
	}
	commitOK = true

	return &pb.DeleteFileResponse{Success: true, Message: "file deleted"}, nil
}

// ListFiles — список файлов пользователя.
// Если team_id указан: возвращает файлы команды (требует membership).
// Иначе: личные файлы пользователя (owner=user, team_id IS NULL).
func (s *fileServer) ListFiles(ctx context.Context, req *pb.ListFilesRequest) (*pb.ListFilesResponse, error) {
	var rows *sql.Rows
	var err error

	if req.TeamId != "" {
		// Сначала проверим что user — member команды
		var role string
		memberErr := s.db.QueryRowContext(ctx,
			`SELECT role FROM team_members WHERE team_id = $1 AND user_id = $2`,
			req.TeamId, req.UserId,
		).Scan(&role)
		if memberErr == sql.ErrNoRows {
			return nil, status.Error(codes.PermissionDenied, "not a member of this team")
		}
		if memberErr != nil {
			return nil, status.Error(codes.Internal, "db error checking team membership")
		}

		// Файлы команды — через team_file_links (reference semantics)
		rows, err = s.db.QueryContext(ctx,
			`SELECT f.id, f.name, fv.version_num, fv.size_bytes, f.owner_id
			 FROM files f
			 JOIN team_file_links tfl ON tfl.file_id = f.id
			 JOIN file_versions fv ON fv.file_id = f.id
			 WHERE tfl.team_id = $1 AND f.is_deleted = false
			   AND fv.version_num = (SELECT MAX(version_num) FROM file_versions WHERE file_id = f.id)
			 ORDER BY tfl.added_at DESC`,
			req.TeamId,
		)
	} else {
		// Личные файлы: owner=user И НЕ привязаны к команде
		rows, err = s.db.QueryContext(ctx,
			`SELECT f.id, f.name, fv.version_num, fv.size_bytes, f.owner_id
			 FROM files f
			 JOIN file_versions fv ON fv.file_id = f.id
			 WHERE f.owner_id = $1 AND f.team_id IS NULL AND f.is_deleted = false
			   AND fv.version_num = (SELECT MAX(version_num) FROM file_versions WHERE file_id = f.id)
			 ORDER BY f.created_at DESC`,
			req.UserId,
		)
	}

	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	var files []*pb.FileInfo
	for rows.Next() {
		fi := &pb.FileInfo{}
		rows.Scan(&fi.FileId, &fi.Filename, &fi.Version, &fi.Size, &fi.OwnerId)
		files = append(files, fi)
	}
	return &pb.ListFilesResponse{Files: files}, nil
}

func (s *fileServer) saveFile(content []byte, hash, filename string) (string, error) {
	dir := filepath.Join(s.storageRoot, hash[:2])
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	ext := filepath.Ext(filename)
	path := filepath.Join(dir, fmt.Sprintf("%s%s", hash, ext))
	return path, os.WriteFile(path, content, 0644)
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

func (s *fileServer) ListSharedFiles(ctx context.Context, req *pb.ListSharedFilesRequest) (*pb.ListSharedFilesResponse, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT f.id AS file_id, f.name AS filename, fv.version_num AS version,
		        fv.size_bytes AS size, f.owner_id, u.username AS owner_name,
		        p.can_read, p.can_write, p.can_delete, p.can_share
		 FROM permissions p
		 JOIN files f ON f.id = p.resource_id AND f.is_deleted = false
		 JOIN users u ON u.id = f.owner_id
		 JOIN file_versions fv ON fv.file_id = f.id
		 WHERE p.user_id = $1
		   AND p.resource_type = 'file'
		   AND fv.version_num = (SELECT MAX(version_num) FROM file_versions WHERE file_id = f.id)
		 ORDER BY f.created_at DESC`,
		req.UserId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	var files []*pb.SharedFileInfo
	for rows.Next() {
		f := &pb.SharedFileInfo{}
		if err := rows.Scan(
			&f.FileId, &f.Filename, &f.Version, &f.Size,
			&f.OwnerId, &f.OwnerName,
			&f.CanRead, &f.CanWrite, &f.CanDelete, &f.CanShare,
		); err != nil {
			continue
		}
		files = append(files, f)
	}
	return &pb.ListSharedFilesResponse{Files: files}, nil
}

// linkToTeam — добавляет файл в команду через team_file_links (idempotent).
func linkToTeam(ctx context.Context, tx *sql.Tx, teamID, fileID, addedBy string) error {
	if teamID == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO team_file_links (team_id, file_id, added_by)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (team_id, file_id) DO NOTHING`,
		teamID, fileID, addedBy,
	)
	return err
}

// ListFileTeams — возвращает команды в которые залинкован файл.
// Доступ: owner файла или member команды где файл есть.
func (s *fileServer) ListFileTeams(ctx context.Context, req *pb.ListFileTeamsRequest) (*pb.ListFileTeamsResponse, error) {
	if err := s.checkFileAccess(ctx, req.FileId, req.UserId, false); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT t.id, t.name, tfl.added_at, COALESCE(u.username, '')
		 FROM team_file_links tfl
		 JOIN teams t ON t.id = tfl.team_id
		 LEFT JOIN users u ON u.id = tfl.added_by
		 WHERE tfl.file_id = $1
		 ORDER BY tfl.added_at DESC`,
		req.FileId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	var teams []*pb.FileTeam
	for rows.Next() {
		ft := &pb.FileTeam{}
		var addedAt time.Time
		if err := rows.Scan(&ft.TeamId, &ft.TeamName, &addedAt, &ft.AddedBy); err != nil {
			continue
		}
		ft.AddedAt = addedAt.Format(time.RFC3339)
		teams = append(teams, ft)
	}
	return &pb.ListFileTeamsResponse{Teams: teams}, nil
}
