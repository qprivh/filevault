package main

import (
	"context"
	"database/sql"

	pb "filevault/proto/permission"
)

// PermissionStore defines data access for the permission service.
type PermissionStore interface {
	DB() *sql.DB

	IsOwnerOrCanShare(ctx context.Context, userID, resourceID string) (bool, error)
	IsOwner(ctx context.Context, userID, resourceID string) (bool, error)

	InsertPermission(ctx context.Context, req *pb.GrantPermissionRequest) (string, error)
	DeletePermission(ctx context.Context, userID, resourceID string) (bool, error)
	GetPermission(ctx context.Context, userID, resourceID string) (canRead, canWrite, canDelete, canShare bool, err error)
	UpdatePermission(ctx context.Context, req *pb.UpdatePermissionRequest) (bool, error)

	ListResourcePermissions(ctx context.Context, resourceID string) ([]*pb.Permission, error)
	ListUserPermissions(ctx context.Context, userID string) ([]*pb.Permission, error)
}

type postgresPermStore struct {
	db *sql.DB
}

func newPermStore(db *sql.DB) PermissionStore {
	return &postgresPermStore{db: db}
}

func (s *postgresPermStore) DB() *sql.DB { return s.db }

func (s *postgresPermStore) IsOwnerOrCanShare(ctx context.Context, userID, resourceID string) (bool, error) {
	var allowed bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS(
		    SELECT 1 FROM files WHERE id = $1 AND owner_id = $2 AND is_deleted = false
		    UNION
		    SELECT 1 FROM permissions WHERE resource_id = $1 AND user_id = $2 AND can_share = true
		 )`,
		resourceID, userID,
	).Scan(&allowed)
	return allowed, err
}

func (s *postgresPermStore) IsOwner(ctx context.Context, userID, resourceID string) (bool, error) {
	var allowed bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM files WHERE id = $1 AND owner_id = $2 AND is_deleted = false)`,
		resourceID, userID,
	).Scan(&allowed)
	return allowed, err
}

func (s *postgresPermStore) InsertPermission(ctx context.Context, req *pb.GrantPermissionRequest) (string, error) {
	var permID string
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO permissions (user_id, resource_id, resource_type, can_read, can_write, can_delete, can_share, granted_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		req.UserId, req.ResourceId, req.ResourceType,
		req.Perms.CanRead, req.Perms.CanWrite, req.Perms.CanDelete, req.Perms.CanShare,
		req.GrantedBy,
	).Scan(&permID)
	return permID, err
}

func (s *postgresPermStore) DeletePermission(ctx context.Context, userID, resourceID string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM permissions WHERE user_id = $1 AND resource_id = $2`,
		userID, resourceID,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *postgresPermStore) GetPermission(ctx context.Context, userID, resourceID string) (bool, bool, bool, bool, error) {
	var canRead, canWrite, canDelete, canShare bool
	err := s.db.QueryRowContext(ctx,
		`SELECT can_read, can_write, can_delete, can_share FROM permissions
		 WHERE user_id = $1 AND resource_id = $2`,
		userID, resourceID,
	).Scan(&canRead, &canWrite, &canDelete, &canShare)
	return canRead, canWrite, canDelete, canShare, err
}

func (s *postgresPermStore) UpdatePermission(ctx context.Context, req *pb.UpdatePermissionRequest) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE permissions SET can_read = $1, can_write = $2, can_delete = $3, can_share = $4
		 WHERE user_id = $5 AND resource_id = $6`,
		req.Perms.CanRead, req.Perms.CanWrite, req.Perms.CanDelete, req.Perms.CanShare,
		req.UserId, req.ResourceId,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *postgresPermStore) ListResourcePermissions(ctx context.Context, resourceID string) ([]*pb.Permission, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.id, p.user_id, p.resource_id, p.resource_type,
		        p.can_read, p.can_write, p.can_delete, p.can_share,
		        COALESCE(p.granted_by::text, ''), p.granted_at,
		        COALESCE(u.username, ''), COALESCE(u.email, '')
		 FROM permissions p
		 LEFT JOIN users u ON u.id = p.user_id
		 WHERE p.resource_id = $1
		 ORDER BY p.granted_at DESC`,
		resourceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPermRows(rows), nil
}

func (s *postgresPermStore) ListUserPermissions(ctx context.Context, userID string) ([]*pb.Permission, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.id, p.user_id, p.resource_id, p.resource_type,
		        p.can_read, p.can_write, p.can_delete, p.can_share,
		        COALESCE(p.granted_by::text, ''), p.granted_at,
		        COALESCE(u.username, ''), COALESCE(u.email, '')
		 FROM permissions p
		 LEFT JOIN users u ON u.id = p.user_id
		 WHERE p.user_id = $1
		 ORDER BY p.granted_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPermRows(rows), nil
}

func scanPermRows(rows *sql.Rows) []*pb.Permission {
	var perms []*pb.Permission
	for rows.Next() {
		p := &pb.Permission{Perms: &pb.Perms{}}
		var grantedAt interface{}
		err := rows.Scan(
			&p.Id, &p.UserId, &p.ResourceId, &p.ResourceType,
			&p.Perms.CanRead, &p.Perms.CanWrite, &p.Perms.CanDelete, &p.Perms.CanShare,
			&p.GrantedBy, &grantedAt, &p.Username, &p.Email,
		)
		if err != nil {
			continue
		}
		if t, ok := grantedAt.(interface{ String() string }); ok {
			p.GrantedAt = t.String()
		}
		perms = append(perms, p)
	}
	return perms
}
