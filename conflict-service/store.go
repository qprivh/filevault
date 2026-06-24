package main

import (
	"context"
	"database/sql"
	"time"

	pb "filevault/proto/conflict"
)

type ConflictStore interface {
	DB() *sql.DB
	InsertConflict(ctx context.Context, fileID, userID string, basedOn, current int32, content []byte, contentHash string) (string, error)
	GetConflict(ctx context.Context, conflictID, userID string) (*pb.Conflict, []byte, error)
	ListUserConflicts(ctx context.Context, userID, status string) ([]*pb.Conflict, error)
	ListFileConflicts(ctx context.Context, fileID string) ([]*pb.Conflict, error)
	ResolveConflict(ctx context.Context, conflictID, userID, resolution string) (bool, error)
	AbandonConflict(ctx context.Context, conflictID, userID string) (bool, error)
	GetFileOwner(ctx context.Context, fileID string) (string, bool, error)
	CheckFileReadAccess(ctx context.Context, userID, fileID string) (bool, error)
}

type postgresConflictStore struct {
	db *sql.DB
}

func newConflictStore(db *sql.DB) ConflictStore {
	return &postgresConflictStore{db: db}
}

func (s *postgresConflictStore) DB() *sql.DB { return s.db }

func (s *postgresConflictStore) InsertConflict(ctx context.Context, fileID, userID string, basedOn, current int32, content []byte, contentHash string) (string, error) {
	var conflictID string
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO conflicts (file_id, user_id, based_on_version, current_version, conflicting_content, conflicting_hash)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		fileID, userID, basedOn, current, content, contentHash,
	).Scan(&conflictID)
	return conflictID, err
}

func scanConflictRow(scanner interface {
	Scan(dest ...interface{}) error
}) (*pb.Conflict, []byte, error) {
	c := &pb.Conflict{}
	var content []byte
	var resolution sql.NullString
	var resolvedVersion sql.NullInt32
	var detectedAt, resolvedAt interface{}

	err := scanner.Scan(
		&c.Id, &c.FileId, &c.UserId, &c.BasedOnVersion, &c.CurrentVersion,
		&content, &c.ConflictingHash, &c.Status,
		&resolution, &resolvedVersion, &detectedAt, &resolvedAt,
	)
	if err != nil {
		return nil, nil, err
	}

	if resolution.Valid {
		c.Resolution = resolution.String
	}
	if resolvedVersion.Valid {
		c.ResolvedVersion = resolvedVersion.Int32
	}
	c.DetectedAt = timeToString(detectedAt)
	c.ResolvedAt = timeToString(resolvedAt)

	return c, content, nil
}

func (s *postgresConflictStore) GetConflict(ctx context.Context, conflictID, userID string) (*pb.Conflict, []byte, error) {
	return scanConflictRow(s.db.QueryRowContext(ctx,
		`SELECT id, file_id, user_id, based_on_version, current_version,
		        conflicting_content, conflicting_hash, status,
		        resolution, resolved_version, detected_at, resolved_at
		 FROM conflicts WHERE id = $1 AND user_id = $2`,
		conflictID, userID,
	))
}

func (s *postgresConflictStore) ListUserConflicts(ctx context.Context, userID, status string) ([]*pb.Conflict, error) {
	var rows *sql.Rows
	var err error

	if status != "" {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, file_id, user_id, based_on_version, current_version,
			        conflicting_hash, status, resolution, resolved_version,
			        detected_at, resolved_at
			 FROM conflicts WHERE user_id = $1 AND status = $2
			 ORDER BY detected_at DESC`,
			userID, status,
		)
	} else {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, file_id, user_id, based_on_version, current_version,
			        conflicting_hash, status, resolution, resolved_version,
			        detected_at, resolved_at
			 FROM conflicts WHERE user_id = $1
			 ORDER BY detected_at DESC`,
			userID,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanConflicts(rows), nil
}

func (s *postgresConflictStore) ListFileConflicts(ctx context.Context, fileID string) ([]*pb.Conflict, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, file_id, user_id, based_on_version, current_version,
		        conflicting_hash, status, resolution, resolved_version,
		        detected_at, resolved_at
		 FROM conflicts WHERE file_id = $1
		 ORDER BY detected_at DESC`,
		fileID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanConflicts(rows), nil
}

func (s *postgresConflictStore) ResolveConflict(ctx context.Context, conflictID, userID, resolution string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE conflicts SET status = $1, resolution = $2, resolved_at = $3
		 WHERE id = $4 AND user_id = $5 AND status = 'detected'`,
		"resolved", resolution, time.Now(), conflictID, userID,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *postgresConflictStore) AbandonConflict(ctx context.Context, conflictID, userID string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE conflicts SET status = $1, resolved_at = $2
		 WHERE id = $3 AND user_id = $4 AND status = 'detected'`,
		"abandoned", time.Now(), conflictID, userID,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *postgresConflictStore) GetFileOwner(ctx context.Context, fileID string) (string, bool, error) {
	var ownerID string
	var isDeleted bool
	err := s.db.QueryRowContext(ctx,
		`SELECT owner_id, is_deleted FROM files WHERE id = $1`,
		fileID,
	).Scan(&ownerID, &isDeleted)
	return ownerID, isDeleted, err
}

func (s *postgresConflictStore) CheckFileReadAccess(ctx context.Context, userID, fileID string) (bool, error) {
	var canRead bool
	err := s.db.QueryRowContext(ctx,
		`SELECT can_read FROM permissions WHERE user_id = $1 AND resource_id = $2 AND resource_type = 'file'`,
		userID, fileID,
	).Scan(&canRead)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return canRead, err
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
