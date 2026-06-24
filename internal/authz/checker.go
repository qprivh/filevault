// Package authz provides shared authorization helpers for gRPC services.
//
// Services must connect to the same Postgres database — the checker queries
// the files, team_file_links, team_members, and permissions tables directly.
// This replaces per-service checkFileAccess duplication while keeping the
// same query logic and error semantics.
package authz

import (
	"context"
	"database/sql"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Checker performs file access checks against a shared database.
type Checker struct {
	db *sql.DB
}

// NewChecker creates a Checker backed by the given database handle.
func NewChecker(db *sql.DB) *Checker {
	return &Checker{db: db}
}

// CheckFileAccess verifies that userID has access to fileID.
// If needWrite is true, the user must have write permission (or be owner,
// admin, editor). If false, read access is sufficient.
//
// Returns nil on success, or a gRPC status error on failure:
//   - NotFound     — file doesn't exist or is deleted
//   - PermissionDenied — user lacks the required access level
//   - Internal     — unexpected database error
func (c *Checker) CheckFileAccess(ctx context.Context, fileID, userID string, needWrite bool) error {
	var ownerID string
	var isDeleted bool
	err := c.db.QueryRowContext(ctx,
		`SELECT owner_id, is_deleted FROM files WHERE id = $1`,
		fileID,
	).Scan(&ownerID, &isDeleted)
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

	// Team-linked file — check role in any team this file is linked to
	{
		var role string
		err := c.db.QueryRowContext(ctx,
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

	// Direct permissions
	var canRead, canWrite bool
	err = c.db.QueryRowContext(ctx,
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
