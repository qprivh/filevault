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

	pb "filevault/proto/conflict"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type conflictServer struct {
	pb.UnimplementedConflictServiceServer
	db          *sql.DB
	audit       *AuditClient
	storageRoot string
}

func validResolution(r string) bool {
	return r == "keep_mine" || r == "keep_theirs" || r == "merged"
}

// ===== DetectConflict =====

func (s *conflictServer) DetectConflict(ctx context.Context, req *pb.DetectConflictRequest) (*pb.DetectConflictResponse, error) {

	// Нет конфликта если based_on совпадает с current
	if req.BasedOnVersion >= req.CurrentVersion {
		return &pb.DetectConflictResponse{Created: false}, nil
	}

	var conflictID string
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO conflicts
		   (file_id, user_id, based_on_version, current_version, conflicting_content, conflicting_hash)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING id`,
		req.FileId, req.UserId, req.BasedOnVersion, req.CurrentVersion,
		req.Content, req.ContentHash,
	).Scan(&conflictID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to record conflict: %v", err)
	}

	s.audit.Log(req.UserId, "conflict_detected", req.FileId,
		`{"based_on":`+itoa(int(req.BasedOnVersion))+`,"current":`+itoa(int(req.CurrentVersion))+`}`)

	return &pb.DetectConflictResponse{
		ConflictId: conflictID,
		Created:    true,
	}, nil
}

// ===== GetConflict =====

func (s *conflictServer) GetConflict(ctx context.Context, req *pb.GetConflictRequest) (*pb.GetConflictResponse, error) {

	c := &pb.Conflict{}
	var content []byte
	var resolution sql.NullString
	var resolvedVersion sql.NullInt32
	var detectedAt, resolvedAt interface{}

	err := s.db.QueryRowContext(ctx,
		`SELECT id, file_id, user_id, based_on_version, current_version,
		        conflicting_content, conflicting_hash, status,
		        resolution, resolved_version, detected_at, resolved_at
		 FROM conflicts
		 WHERE id = $1 AND user_id = $2`,
		req.ConflictId, req.UserId,
	).Scan(
		&c.Id, &c.FileId, &c.UserId, &c.BasedOnVersion, &c.CurrentVersion,
		&content, &c.ConflictingHash, &c.Status,
		&resolution, &resolvedVersion, &detectedAt, &resolvedAt,
	)
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "conflict not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}

	if resolution.Valid {
		c.Resolution = resolution.String
	}
	if resolvedVersion.Valid {
		c.ResolvedVersion = resolvedVersion.Int32
	}
	c.DetectedAt = timeToString(detectedAt)
	c.ResolvedAt = timeToString(resolvedAt)

	return &pb.GetConflictResponse{
		Conflict:           c,
		ConflictingContent: content,
	}, nil
}

// ===== ListUserConflicts =====

func (s *conflictServer) ListUserConflicts(ctx context.Context, req *pb.ListUserConflictsRequest) (*pb.ListUserConflictsResponse, error) {

	var rows *sql.Rows
	var err error

	if req.Status != "" {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, file_id, user_id, based_on_version, current_version,
			        conflicting_hash, status, resolution, resolved_version,
			        detected_at, resolved_at
			 FROM conflicts
			 WHERE user_id = $1 AND status = $2
			 ORDER BY detected_at DESC`,
			req.UserId, req.Status,
		)
	} else {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, file_id, user_id, based_on_version, current_version,
			        conflicting_hash, status, resolution, resolved_version,
			        detected_at, resolved_at
			 FROM conflicts
			 WHERE user_id = $1
			 ORDER BY detected_at DESC`,
			req.UserId,
		)
	}

	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	return &pb.ListUserConflictsResponse{Conflicts: scanConflicts(rows)}, nil
}

// ===== ListFileConflicts =====

func (s *conflictServer) ListFileConflicts(ctx context.Context, req *pb.ListFileConflictsRequest) (*pb.ListFileConflictsResponse, error) {

	rows, err := s.db.QueryContext(ctx,
		`SELECT id, file_id, user_id, based_on_version, current_version,
		        conflicting_hash, status, resolution, resolved_version,
		        detected_at, resolved_at
		 FROM conflicts
		 WHERE file_id = $1
		 ORDER BY detected_at DESC`,
		req.FileId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	return &pb.ListFileConflictsResponse{Conflicts: scanConflicts(rows)}, nil
}

// ===== ResolveConflict =====

func (s *conflictServer) ResolveConflict(ctx context.Context, req *pb.ResolveConflictRequest) (*pb.ResolveConflictResponse, error) {

	if !validResolution(req.Resolution) {
		return nil, status.Error(codes.InvalidArgument, "invalid resolution; must be keep_mine, keep_theirs, or merged")
	}

	if req.Resolution == "merged" && len(req.MergedContent) == 0 {
		return nil, status.Error(codes.InvalidArgument, "merged resolution requires merged_content")
	}

	// Всё разрешение конфликта атомарно: читаем конфликт, при необходимости
	// создаём новую версию файла и помечаем конфликт resolved в одной транзакции.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to start transaction")
	}
	defer tx.Rollback()

	var fileID, conflictingHash, statusVal string
	var currentVersion int32
	var conflictingContent []byte
	err = tx.QueryRowContext(ctx,
		`SELECT file_id, current_version, conflicting_content, conflicting_hash, status
		 FROM conflicts
		 WHERE id = $1 AND user_id = $2
		 FOR UPDATE`,
		req.ConflictId, req.UserId,
	).Scan(&fileID, &currentVersion, &conflictingContent, &conflictingHash, &statusVal)
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "conflict not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if statusVal != "detected" {
		return nil, status.Error(codes.FailedPrecondition, "conflict already closed")
	}

	// resolved_version указывает на версию, которая стала актуальной после разрешения.
	resolvedVersion := currentVersion

	// keep_theirs — оставляем текущую версию, новую не создаём.
	// keep_mine/merged — создаём новую версию файла с соответствующим содержимым.
	if req.Resolution != "keep_theirs" {
		var content []byte
		var hash string
		if req.Resolution == "keep_mine" {
			content = conflictingContent
			hash = conflictingHash
		} else { // merged
			content = req.MergedContent
			sum := sha256.Sum256(content)
			hash = hex.EncodeToString(sum[:])
		}

		var maxVersion int32
		if err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(MAX(version_num), 0) FROM file_versions WHERE file_id = $1`,
			fileID,
		).Scan(&maxVersion); err != nil {
			return nil, status.Error(codes.Internal, "db error reading versions")
		}
		resolvedVersion = maxVersion + 1

		path, err := s.saveFile(content, hash)
		if err != nil {
			return nil, status.Error(codes.Internal, "failed to store resolved content")
		}

		if _, err := tx.ExecContext(ctx,
			`INSERT INTO file_versions
			   (file_id, version_num, file_path, file_hash, size_bytes, uploaded_by, comment)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			fileID, resolvedVersion, path, hash, int64(len(content)), req.UserId,
			fmt.Sprintf("conflict resolved (%s)", req.Resolution),
		); err != nil {
			return nil, status.Error(codes.Internal, "failed to create resolved version")
		}
	}

	res, err := tx.ExecContext(ctx,
		`UPDATE conflicts
		 SET status = 'resolved', resolution = $1, resolved_version = $2, resolved_at = $3
		 WHERE id = $4 AND user_id = $5 AND status = 'detected'`,
		req.Resolution, resolvedVersion, time.Now(),
		req.ConflictId, req.UserId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return nil, status.Error(codes.NotFound, "conflict not found or already resolved")
	}

	if err := tx.Commit(); err != nil {
		return nil, status.Error(codes.Internal, "commit failed")
	}

	s.audit.Log(req.UserId, "conflict_resolved", req.ConflictId,
		`{"resolution":"`+req.Resolution+`","resolved_version":`+itoa(int(resolvedVersion))+`}`)

	return &pb.ResolveConflictResponse{
		Success:         true,
		ResolvedVersion: resolvedVersion,
		Message:         "conflict resolved as " + req.Resolution,
	}, nil
}

// saveFile — сохраняет содержимое разрешённого конфликта в общее хранилище
// по тому же layout, что и file-service: storageRoot/<hash[:2]>/<hash>.
func (s *conflictServer) saveFile(content []byte, hash string) (string, error) {
	root := s.storageRoot
	if root == "" {
		root = "./storage"
	}
	prefix := hash
	if len(hash) >= 2 {
		prefix = hash[:2]
	}
	dir := filepath.Join(root, prefix)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, hash)
	return path, os.WriteFile(path, content, 0644)
}

// ===== AbandonConflict =====

func (s *conflictServer) AbandonConflict(ctx context.Context, req *pb.AbandonConflictRequest) (*pb.AbandonConflictResponse, error) {

	res, err := s.db.ExecContext(ctx,
		`UPDATE conflicts
		 SET status = $1, resolved_at = $2
		 WHERE id = $3 AND user_id = $4 AND status = 'detected'`,
		"abandoned", time.Now(),
		req.ConflictId, req.UserId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return nil, status.Error(codes.NotFound, "conflict not found or already closed")
	}

	s.audit.Log(req.UserId, "conflict_abandoned", req.ConflictId, "{}")

	return &pb.AbandonConflictResponse{
		Success: true,
		Message: "conflict abandoned",
	}, nil
}

// ===== Helpers =====

func scanConflicts(rows *sql.Rows) []*pb.Conflict {
	var list []*pb.Conflict
	for rows.Next() {
		c := &pb.Conflict{}
		var resolution sql.NullString
		var resolvedVersion sql.NullInt32
		var detectedAt, resolvedAt interface{}

		err := rows.Scan(
			&c.Id, &c.FileId, &c.UserId, &c.BasedOnVersion, &c.CurrentVersion,
			&c.ConflictingHash, &c.Status,
			&resolution, &resolvedVersion, &detectedAt, &resolvedAt,
		)
		if err != nil {
			continue
		}

		if resolution.Valid {
			c.Resolution = resolution.String
		}
		if resolvedVersion.Valid {
			c.ResolvedVersion = resolvedVersion.Int32
		}
		c.DetectedAt = timeToString(detectedAt)
		c.ResolvedAt = timeToString(resolvedAt)

		list = append(list, c)
	}
	return list
}

func timeToString(v interface{}) string {
	if v == nil {
		return ""
	}
	if t, ok := v.(interface{ String() string }); ok {
		return t.String()
	}
	return ""
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	digits := []byte{}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	if neg {
		digits = append([]byte{'-'}, digits...)
	}
	return string(digits)
}
