package main

import (
	"context"
	"database/sql"
	"filevault/internal/audit"
	"time"

	pb "filevault/proto/conflict"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type conflictServer struct {
	pb.UnimplementedConflictServiceServer
	db    *sql.DB
	audit *audit.Client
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

	s.audit.Log(ctx, s.db, req.UserId, "conflict_detected", req.FileId,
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

// ===== ListFileConflicts =====

func (s *conflictServer) ListFileConflicts(ctx context.Context, req *pb.ListFileConflictsRequest) (*pb.ListFileConflictsResponse, error) {

	// 0.4 — проверка доступа: только owner или юзер с can_read
	var ownerID string
	var isDeleted bool
	err := s.db.QueryRowContext(ctx,
		`SELECT owner_id, is_deleted FROM files WHERE id = $1`,
		req.FileId,
	).Scan(&ownerID, &isDeleted)
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "file not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error checking file")
	}
	if isDeleted {
		return nil, status.Error(codes.NotFound, "file not found")
	}

	if ownerID != req.UserId {
		var canRead bool
		err := s.db.QueryRowContext(ctx,
			`SELECT can_read FROM permissions
			 WHERE user_id = $1 AND resource_id = $2 AND resource_type = 'file'`,
			req.UserId, req.FileId,
		).Scan(&canRead)
		if err == sql.ErrNoRows || (err == nil && !canRead) {
			return nil, status.Error(codes.PermissionDenied, "no access to this file")
		}
		if err != nil && err != sql.ErrNoRows {
			return nil, status.Error(codes.Internal, "db error checking permissions")
		}
	}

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

	// Резолвед версия пока 0 — file-service сам создаст новую версию.
	// Здесь только фиксируем факт резолва.
	var resolvedVersion sql.NullInt32

	res, err := s.db.ExecContext(ctx,
		`UPDATE conflicts
		 SET status = $1, resolution = $2, resolved_version = $3, resolved_at = $4
		 WHERE id = $5 AND user_id = $6 AND status = 'detected'`,
		"resolved", req.Resolution, resolvedVersion, time.Now(),
		req.ConflictId, req.UserId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return nil, status.Error(codes.NotFound, "conflict not found or already resolved")
	}

	s.audit.Log(ctx, s.db, req.UserId, "conflict_resolved", req.ConflictId,
		`{"resolution":"`+req.Resolution+`"}`)

	return &pb.ResolveConflictResponse{
		Success: true,
		Message: "conflict resolved as " + req.Resolution,
	}, nil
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

	s.audit.Log(ctx, s.db, req.UserId, "conflict_abandoned", req.ConflictId, "{}")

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
