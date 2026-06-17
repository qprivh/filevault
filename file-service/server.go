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

	// 1. Считаем хэш контента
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

	// Открываем транзакцию
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to begin transaction")
	}

	// Трекеры для cleanup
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

	// 2. Advisory lock на (owner, filename) — предотвращает гонку
	lockKey := advisoryLockKey(req.UserId, req.Filename)
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", lockKey); err != nil {
		return nil, status.Error(codes.Internal, "failed to acquire lock")
	}

	// 3. Дедупликация по хэшу
	var existingPath, existingHash string
	hashErr := tx.QueryRowContext(ctx,
		"SELECT file_path, file_hash FROM file_versions WHERE file_hash = $1 LIMIT 1",
		fileHash,
	).Scan(&existingPath, &existingHash)
	hashExists := hashErr == nil

	// 4. Ищем файл с таким именем — свой или shared с правом записи
	// (свой приоритетнее через ORDER BY)
	var fileID, fileOwnerID string
	nameErr := tx.QueryRowContext(ctx,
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
	nameExists := nameErr == nil
	_ = fileOwnerID // зарезервировано для audit logging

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
			if err := tx.Commit(); err != nil {
				return nil, status.Error(codes.Internal, "commit failed")
			}
			commitOK = true
			s.audit.Log(req.UserId, "upload_duplicate", fileID, `{"filename":"`+req.Filename+`"}`)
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
				if err := tx.Commit(); err != nil {
					return nil, status.Error(codes.Internal, "commit failed")
				}
				commitOK = true
				s.audit.Log(req.UserId, "upload_conflict", fileID,
					`{"filename":"`+req.Filename+`","conflict_id":"`+conflictID+`"}`)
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

		if err := tx.Commit(); err != nil {
			return nil, status.Error(codes.Internal, "commit failed")
		}
		commitOK = true

		s.audit.Log(req.UserId, "upload_new_version", fileID,
			`{"filename":"`+req.Filename+`","version":`+itoa(int(newVersion))+`}`)
		return &pb.UploadResponse{
			FileId: fileID, Version: newVersion, FileHash: fileHash,
			Status: "new_version", Message: fmt.Sprintf("uploaded as version %d", newVersion),
		}, nil
	}

	// 5. Файла с таким именем нет — создаём новый
	filePath, err := s.resolveFilePath(req.Content, fileHash, req.Filename, existingPath, hashExists)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to save file")
	}
	if !hashExists {
		savedFilePath = filePath
		fileWasSaved = true
	}

	// Имя оригинала для CASE 3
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

	var teamID *string
	if req.TeamId != "" {
		teamID = &req.TeamId
	}
	err = tx.QueryRowContext(ctx,
		`INSERT INTO files (name, owner_id, team_id)
		 VALUES ($1, $2, $3) RETURNING id`,
		req.Filename, req.UserId, teamID,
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

	if err := tx.Commit(); err != nil {
		return nil, status.Error(codes.Internal, "commit failed")
	}
	commitOK = true

	// CASE 3: different name + same hash
	if hashExists {
		s.audit.Log(req.UserId, "upload_dedup", fileID,
			`{"filename":"`+req.Filename+`","duplicate_of":"`+duplicateOf+`"}`)
		return &pb.UploadResponse{
			FileId: fileID, Version: 1, FileHash: fileHash,
			Status: "content_exists", Message: "content identical to existing file",
			DuplicateOf: duplicateOf,
		}, nil
	}

	// CASE 4: new file
	s.audit.Log(req.UserId, "upload_created", fileID, `{"filename":"`+req.Filename+`"}`)
	return &pb.UploadResponse{
		FileId: fileID, Version: 1, FileHash: fileHash,
		Status: "created", Message: "new file uploaded",
	}, nil
}

// advisoryLockKey — детерминированный int64 ключ для pg_advisory_xact_lock
func advisoryLockKey(userID, filename string) int64 {
	h := sha256.Sum256([]byte(userID + "::" + filename))
	// Берём первые 8 байт и интерпретируем как int64
	var k int64
	for i := 0; i < 8; i++ {
		k = (k << 8) | int64(h[i])
	}
	return k
}

// resolveFilePath — определяет путь для файла с учётом дедупликации
func (s *fileServer) resolveFilePath(content []byte, hash, filename, existingPath string, hashExists bool) (string, error) {
	if hashExists {
		return existingPath, nil
	}
	return s.saveFile(content, hash, filename)
}

// GetFile — получение файла по ID
func (s *fileServer) GetFile(ctx context.Context, req *pb.GetFileRequest) (*pb.GetFileResponse, error) {

	var filename, filePath string
	var versionNum int32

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
	s.audit.Log(req.UserId, "download", req.FileId, `{"filename":"`+filename+`"}`)
	return &pb.GetFileResponse{
		FileId:   req.FileId,
		Filename: filename,
		Content:  content,
		Version:  versionNum,
	}, nil
}

// DeleteFile — мягкое удаление (soft delete)
func (s *fileServer) DeleteFile(ctx context.Context, req *pb.DeleteFileRequest) (*pb.DeleteFileResponse, error) {

	result, err := s.db.ExecContext(ctx,
		"UPDATE files SET is_deleted = true, updated_at = $1 WHERE id = $2 AND owner_id = $3",
		time.Now(), req.FileId, req.UserId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return nil, status.Error(codes.NotFound, "file not found or not owner")
	}
	s.audit.Log(req.UserId, "delete", req.FileId, "{}")
	return &pb.DeleteFileResponse{
		Success: true,
		Message: "file deleted",
	}, nil
}

// ListFiles — список файлов команды
func (s *fileServer) ListFiles(ctx context.Context, req *pb.ListFilesRequest) (*pb.ListFilesResponse, error) {

	rows, err := s.db.QueryContext(ctx,
		`SELECT f.id, f.name, fv.version_num, fv.size_bytes, f.owner_id
		 FROM files f
		 JOIN file_versions fv ON fv.file_id = f.id
		 WHERE f.owner_id = $1 AND f.is_deleted = false
		 AND fv.version_num = (
		   SELECT MAX(version_num) FROM file_versions WHERE file_id = f.id
		 )
		 ORDER BY f.created_at DESC`,
		req.UserId,
	)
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

// saveFile — сохраняет файл на диск
func (s *fileServer) saveFile(content []byte, hash, filename string) (string, error) {
	dir := filepath.Join(s.storageRoot, hash[:2])
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	ext := filepath.Ext(filename)
	path := filepath.Join(dir, fmt.Sprintf("%s%s", hash, ext))
	return path, os.WriteFile(path, content, 0644)
}

// itoa converts int to string
func itoa(n int) string {
	return strconv.Itoa(n)
}

// ListSharedFiles — файлы, расшаренные с этим пользователем (он не owner)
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
