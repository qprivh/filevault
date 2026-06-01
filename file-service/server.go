package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	pb "filevault/proto/file"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fileServer struct {
	pb.UnimplementedFileServiceServer
	db          *sql.DB
	storageRoot string
}

// UploadFile — загрузка файла с дедупликацией по SHA-256
func (s *fileServer) UploadFile(ctx context.Context, req *pb.UploadRequest) (*pb.UploadResponse, error) {

	// Считаем хэш файла
	hash := sha256.Sum256(req.Content)
	fileHash := hex.EncodeToString(hash[:])

	// Проверяем дедупликацию — есть ли уже файл с таким хэшем?
	var existingPath string
	err := s.db.QueryRowContext(ctx,
		"SELECT file_path FROM file_versions WHERE file_hash = $1 LIMIT 1",
		fileHash,
	).Scan(&existingPath)

	var filePath string
	if err == sql.ErrNoRows {
		// Файла нет — сохраняем на диск
		filePath, err = s.saveFile(req.Content, fileHash, req.Filename)
		if err != nil {
			return nil, status.Error(codes.Internal, "failed to save file")
		}
	} else if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	} else {
		// Дедупликация — используем существующий путь
		filePath = existingPath
	}

	// Создаём запись в files если это новый файл
	var fileID string
	var teamID *string
	if req.TeamId != "" {
		teamID = &req.TeamId
	}
	err = s.db.QueryRowContext(ctx,
		`INSERT INTO files (name, owner_id, team_id)
		VALUES ($1, $2, $3)
		RETURNING id`,
		req.Filename, req.UserId, teamID,
	).Scan(&fileID)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to create file record")
	}

	// Определяем номер версии
	var maxVersion int
	s.db.QueryRowContext(ctx,
		"SELECT COALESCE(MAX(version_num), 0) FROM file_versions WHERE file_id = $1",
		fileID,
	).Scan(&maxVersion)
	newVersion := maxVersion + 1

	// Сохраняем версию
	err = s.db.QueryRowContext(ctx,
		`INSERT INTO file_versions (file_id, version_num, file_path, file_hash, size_bytes, uploaded_by, comment)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		fileID, newVersion, filePath, fileHash, int64(len(req.Content)),
		req.UserId, req.Comment,
	).Scan(new(string))
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to create version")
	}

	return &pb.UploadResponse{
		FileId:   fileID,
		Version:  int32(newVersion),
		FileHash: fileHash,
	}, nil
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
