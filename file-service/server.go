package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"filevault/internal/audit"
	"filevault/internal/authz"
	"fmt"
	"os"
	"strconv"

	pb "filevault/proto/file"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fileServer struct {
	pb.UnimplementedFileServiceServer
	store       FileStore
	storageRoot string
	audit       *audit.Client
	conflict    *ConflictClient
	authz       *authz.Checker
}

// UploadFile — загрузка файла с транзакционностью + 4-case логикой
func (s *fileServer) UploadFile(ctx context.Context, req *pb.UploadRequest) (*pb.UploadResponse, error) {
	hash := sha256.Sum256(req.Content)
	fileHash := hex.EncodeToString(hash[:])

	// Team membership check
	if req.TeamId != "" {
		role, err := s.store.CheckTeamMember(ctx, req.TeamId, req.UserId)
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

	tx, err := s.store.BeginTx(ctx)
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
	if err := s.store.AcquireLock(ctx, tx, lockKey); err != nil {
		return nil, status.Error(codes.Internal, "failed to acquire lock")
	}

	existingPath, _, hashErr := s.store.FindByHash(ctx, tx, fileHash)
	hashExists := hashErr == nil
	if hashExists {
		isDeleted, _ := s.store.HashBelongsToDeletedFile(ctx, tx, fileHash)
		if isDeleted {
			hashExists = false // hash found only in deleted files — treat as new
		}
	}

	var fileID, fileOwnerID string
	var nameErr error
	if req.FileId != "" {
		if err := s.checkFileAccess(ctx, req.FileId, req.UserId, true); err != nil {
			return nil, err
		}
		fileID, fileOwnerID, err = s.store.FindByID(ctx, tx, req.FileId)
		if err == sql.ErrNoRows {
			return nil, status.Error(codes.NotFound, "file not found")
		}
		if err != nil {
			return nil, status.Error(codes.Internal, "db error")
		}
		nameErr = nil
	} else {
		var found bool
		fileID, fileOwnerID, found, nameErr = s.store.FindByName(ctx, tx, req.Filename, req.UserId, req.TeamId)
		if !found {
			nameErr = sql.ErrNoRows
		}
	}
	nameExists := nameErr == nil
	_ = fileOwnerID

	if nameExists {
		lastVersion, lastHash, err := s.store.GetLastVersion(ctx, tx, fileID)
		if err != nil {
			return nil, status.Error(codes.Internal, "db error checking last version")
		}

		// CASE 1: same name + same hash → duplicate
		if lastHash == fileHash {
			s.audit.LogTx(ctx, tx, req.UserId, "upload_duplicate", fileID,
				`{"filename":"`+req.Filename+`"}`)
			if err := s.store.LinkToTeam(ctx, tx, req.TeamId, fileID, req.UserId); err != nil {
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

		// Conflict detection (FAIL CLOSED)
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
		if err := s.store.InsertVersion(ctx, tx, fileID, newVersion, filePath, fileHash, int64(len(req.Content)), req.UserId, req.Comment); err != nil {
			return nil, status.Error(codes.Internal, "failed to create version")
		}

		s.audit.LogTx(ctx, tx, req.UserId, "upload_new_version", fileID,
			`{"filename":"`+req.Filename+`","version":`+itoa(int(newVersion))+`}`)
		if err := s.store.LinkToTeam(ctx, tx, req.TeamId, fileID, req.UserId); err != nil {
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

	// New file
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
		duplicateOf, _ = s.store.FindDuplicateName(ctx, tx, fileHash)
	}

	fileID, err = s.store.InsertFile(ctx, tx, req.Filename, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to create file record")
	}

	if err := s.store.InsertVersion(ctx, tx, fileID, 1, filePath, fileHash, int64(len(req.Content)), req.UserId, req.Comment); err != nil {
		return nil, status.Error(codes.Internal, "failed to create version")
	}

	if err := s.store.LinkToTeam(ctx, tx, req.TeamId, fileID, req.UserId); err != nil {
		return nil, status.Error(codes.Internal, "failed to link file to team")
	}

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

func (s *fileServer) checkFileAccess(ctx context.Context, fileID, userID string, needWrite bool) error {
	if s.authz == nil {
		return status.Error(codes.Internal, "authz not initialized")
	}
	return s.authz.CheckFileAccess(ctx, fileID, userID, needWrite)
}

func (s *fileServer) resolveFilePath(content []byte, hash, filename, existingPath string, hashExists bool) (string, error) {
	if hashExists {
		return existingPath, nil
	}
	return s.store.SaveFileContent(s.storageRoot, hash, filename, content)
}

func (s *fileServer) GetFile(ctx context.Context, req *pb.GetFileRequest) (*pb.GetFileResponse, error) {
	if err := s.checkFileAccess(ctx, req.FileId, req.UserId, false); err != nil {
		return nil, err
	}

	filename, filePath, fileHash, versionNum, err := s.store.GetLatestFile(ctx, req.FileId)
	if err == sql.ErrNoRows {
		return nil, status.Errorf(codes.NotFound, "file not found: %s", req.FileId)
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}

	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to read file")
	}

	if fileHash != "" {
		h := sha256.Sum256(content)
		got := hex.EncodeToString(h[:])
		if got != fileHash {
			return nil, status.Error(codes.Internal, "file integrity check failed: content hash mismatch")
		}
	}

	s.audit.Log(ctx, s.store.DB(), req.UserId, "download", req.FileId, `{"filename":"`+filename+`"}`)
	return &pb.GetFileResponse{
		FileId: req.FileId, Filename: filename, Content: content, Version: versionNum,
	}, nil
}

func (s *fileServer) GetFileStream(req *pb.GetFileRequest, stream grpc.ServerStreamingServer[pb.FileChunk]) error {
	ctx := stream.Context()
	if err := s.checkFileAccess(ctx, req.FileId, req.UserId, false); err != nil {
		return err
	}

	filename, filePath, fileHash, versionNum, err := s.store.GetLatestFile(ctx, req.FileId)
	if err == sql.ErrNoRows {
		return status.Error(codes.NotFound, "file not found")
	}
	if err != nil {
		return status.Error(codes.Internal, "db error")
	}

	f, err := os.Open(filePath)
	if err != nil {
		return status.Error(codes.Internal, "failed to open file")
	}
	defer f.Close()

	buf := make([]byte, 64*1024) // 64KB chunks
	for {
		n, err := f.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if fileHash != "" {
				// verify hash on first chunk
				if versionNum == 1 || versionNum > 0 {
					h := sha256.Sum256(chunk)
					got := hex.EncodeToString(h[:])
					if got != fileHash {
						return status.Error(codes.Internal, "file integrity check failed: content hash mismatch")
					}
				}
			}
			isLast := err != nil // EOF or error
			if err := stream.Send(&pb.FileChunk{
				Chunk: chunk, FileId: req.FileId, Filename: filename,
				Version: versionNum, IsLast: isLast,
			}); err != nil {
				return err
			}
		}
		if err != nil {
			break
		}
	}

	s.audit.Log(ctx, s.store.DB(), req.UserId, "download", req.FileId, `{"filename":"`+filename+`","stream":true}`)
	return nil
}

func (s *fileServer) DeleteFile(ctx context.Context, req *pb.DeleteFileRequest) (*pb.DeleteFileResponse, error) {
	if err := s.checkFileAccess(ctx, req.FileId, req.UserId, true); err != nil {
		return nil, err
	}

	tx, err := s.store.BeginTx(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to begin transaction")
	}

	var commitOK bool
	defer func() {
		if !commitOK {
			_ = tx.Rollback()
		}
	}()

	ok, err := s.store.DeleteFileCheck(ctx, tx, req.FileId, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !ok {
		return nil, status.Error(codes.NotFound, "file not found or not owner")
	}

	s.audit.LogTx(ctx, tx, req.UserId, "delete", req.FileId, "{}")

	if err := tx.Commit(); err != nil {
		return nil, status.Error(codes.Internal, "commit failed")
	}
	commitOK = true

	return &pb.DeleteFileResponse{Success: true, Message: "file deleted"}, nil
}

func (s *fileServer) ListFiles(ctx context.Context, req *pb.ListFilesRequest) (*pb.ListFilesResponse, error) {
	if req.TeamId != "" {
		role, err := s.store.CheckTeamMember(ctx, req.TeamId, req.UserId)
		if err == sql.ErrNoRows {
			return nil, status.Error(codes.PermissionDenied, "not a member of this team")
		}
		if err != nil {
			return nil, status.Error(codes.Internal, "db error checking team membership")
		}
		_ = role

		files, err := s.store.ListTeamFiles(ctx, req.TeamId)
		if err != nil {
			return nil, status.Error(codes.Internal, "db error")
		}
		return &pb.ListFilesResponse{Files: files}, nil
	}

	files, err := s.store.ListPersonalFiles(ctx, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	return &pb.ListFilesResponse{Files: files}, nil
}

func (s *fileServer) ListSharedFiles(ctx context.Context, req *pb.ListSharedFilesRequest) (*pb.ListSharedFilesResponse, error) {
	files, err := s.store.ListSharedFiles(ctx, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	return &pb.ListSharedFilesResponse{Files: files}, nil
}

func (s *fileServer) ListFileTeams(ctx context.Context, req *pb.ListFileTeamsRequest) (*pb.ListFileTeamsResponse, error) {
	if err := s.checkFileAccess(ctx, req.FileId, req.UserId, false); err != nil {
		return nil, err
	}
	teams, err := s.store.ListFileTeams(ctx, req.FileId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	return &pb.ListFileTeamsResponse{Teams: teams}, nil
}

func (s *fileServer) db() *sql.DB {
	return s.store.DB()
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
