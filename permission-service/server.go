package main

import (
	"context"
	"database/sql"
	"filevault/internal/audit"

	pb "filevault/proto/permission"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type permissionServer struct {
	pb.UnimplementedPermissionServiceServer
	db    *sql.DB
	audit *audit.Client
}

// ===== HELPERS =====

func validResourceType(t string) bool {
	return t == "file" || t == "folder"
}

func validAction(a string) bool {
	return a == "read" || a == "write" || a == "delete" || a == "share"
}

// isOwnerOrCanShare — проверяет может ли user управлять правами на ресурс
func (s *permissionServer) isOwnerOrCanShare(ctx context.Context, userID, resourceID string) (bool, error) {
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

// isOwner — простая проверка владельца файла
func (s *permissionServer) isOwner(ctx context.Context, userID, resourceID string) (bool, error) {
	var allowed bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS(
		    SELECT 1 FROM files WHERE id = $1 AND owner_id = $2 AND is_deleted = false
		 )`,
		resourceID, userID,
	).Scan(&allowed)
	return allowed, err
}

// ===== GrantPermission =====

func (s *permissionServer) GrantPermission(ctx context.Context, req *pb.GrantPermissionRequest) (*pb.GrantPermissionResponse, error) {
	if !validResourceType(req.ResourceType) {
		return nil, status.Error(codes.InvalidArgument, "invalid resource_type; must be 'file' or 'folder'")
	}
	if req.Perms == nil {
		return nil, status.Error(codes.InvalidArgument, "perms required")
	}

	authorized, err := s.isOwnerOrCanShare(ctx, req.GrantedBy, req.ResourceId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !authorized {
		return nil, status.Error(codes.PermissionDenied, "you cannot grant permissions on this resource")
	}

	var permID string
	err = s.db.QueryRowContext(ctx,
		`INSERT INTO permissions
		   (user_id, resource_id, resource_type, can_read, can_write, can_delete, can_share, granted_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		 RETURNING id`,
		req.UserId, req.ResourceId, req.ResourceType,
		req.Perms.CanRead, req.Perms.CanWrite, req.Perms.CanDelete, req.Perms.CanShare,
		req.GrantedBy,
	).Scan(&permID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to grant: %v", err)
	}

	s.audit.Log(ctx, s.db, req.GrantedBy, "permission_grant", req.ResourceId,
		`{"user":"`+req.UserId+`","resource_type":"`+req.ResourceType+`"}`)

	return &pb.GrantPermissionResponse{Id: permID, Success: true}, nil
}

// ===== RevokePermission =====

func (s *permissionServer) RevokePermission(ctx context.Context, req *pb.RevokePermissionRequest) (*pb.RevokePermissionResponse, error) {
	authorized, err := s.isOwnerOrCanShare(ctx, req.RevokedBy, req.ResourceId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !authorized {
		return nil, status.Error(codes.PermissionDenied, "you cannot revoke permissions on this resource")
	}

	res, err := s.db.ExecContext(ctx,
		`DELETE FROM permissions WHERE user_id = $1 AND resource_id = $2`,
		req.UserId, req.ResourceId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return nil, status.Error(codes.NotFound, "permission not found")
	}

	s.audit.Log(ctx, s.db, req.RevokedBy, "permission_revoke", req.ResourceId,
		`{"user":"`+req.UserId+`"}`)

	return &pb.RevokePermissionResponse{Success: true, Message: "permission revoked"}, nil
}

// ===== CheckPermission =====

func (s *permissionServer) CheckPermission(ctx context.Context, req *pb.CheckPermissionRequest) (*pb.CheckPermissionResponse, error) {
	if !validAction(req.Action) {
		return nil, status.Error(codes.InvalidArgument, "invalid action; must be read/write/delete/share")
	}

	// Owner всегда имеет полный доступ
	isOwner, err := s.isOwner(ctx, req.UserId, req.ResourceId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if isOwner {
		return &pb.CheckPermissionResponse{Allowed: true}, nil
	}

	// Иначе смотрим explicit permissions
	var canRead, canWrite, canDelete, canShare bool
	err = s.db.QueryRowContext(ctx,
		`SELECT can_read, can_write, can_delete, can_share FROM permissions
		 WHERE user_id = $1 AND resource_id = $2`,
		req.UserId, req.ResourceId,
	).Scan(&canRead, &canWrite, &canDelete, &canShare)

	if err == sql.ErrNoRows {
		return &pb.CheckPermissionResponse{Allowed: false}, nil
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}

	var allowed bool
	switch req.Action {
	case "read":
		allowed = canRead
	case "write":
		allowed = canWrite
	case "delete":
		allowed = canDelete
	case "share":
		allowed = canShare
	}

	return &pb.CheckPermissionResponse{Allowed: allowed}, nil
}

// ===== UpdatePermission =====

func (s *permissionServer) UpdatePermission(ctx context.Context, req *pb.UpdatePermissionRequest) (*pb.UpdatePermissionResponse, error) {
	if req.Perms == nil {
		return nil, status.Error(codes.InvalidArgument, "perms required")
	}

	authorized, err := s.isOwnerOrCanShare(ctx, req.UpdatedBy, req.ResourceId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !authorized {
		return nil, status.Error(codes.PermissionDenied, "not authorized to update permissions")
	}

	res, err := s.db.ExecContext(ctx,
		`UPDATE permissions
		 SET can_read = $1, can_write = $2, can_delete = $3, can_share = $4
		 WHERE user_id = $5 AND resource_id = $6`,
		req.Perms.CanRead, req.Perms.CanWrite, req.Perms.CanDelete, req.Perms.CanShare,
		req.UserId, req.ResourceId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return nil, status.Error(codes.NotFound, "permission not found")
	}

	s.audit.Log(ctx, s.db, req.UpdatedBy, "permission_update", req.ResourceId,
		`{"user":"`+req.UserId+`"}`)

	return &pb.UpdatePermissionResponse{Success: true, Message: "permission updated"}, nil
}

// ===== ListResourcePermissions =====

func (s *permissionServer) ListResourcePermissions(ctx context.Context, req *pb.ListResourcePermissionsRequest) (*pb.ListResourcePermissionsResponse, error) {
	authorized, err := s.isOwnerOrCanShare(ctx, req.RequesterId, req.ResourceId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !authorized {
		return nil, status.Error(codes.PermissionDenied, "not authorized to view permissions")
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT p.id, p.user_id, p.resource_id, p.resource_type, p.can_read, p.can_write, p.can_delete, p.can_share, COALESCE(p.granted_by::text, ''), p.granted_at, COALESCE(u.username, ''), COALESCE(u.email, '') FROM permissions p LEFT JOIN users u ON u.id = p.user_id
		 WHERE p.resource_id = $1
         ORDER BY p.granted_at DESC`,
		req.ResourceId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	return &pb.ListResourcePermissionsResponse{Permissions: scanPermissions(rows)}, nil
}

// ===== ListUserPermissions =====

func (s *permissionServer) ListUserPermissions(ctx context.Context, req *pb.ListUserPermissionsRequest) (*pb.ListUserPermissionsResponse, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.id, p.user_id, p.resource_id, p.resource_type, p.can_read, p.can_write, p.can_delete, p.can_share, COALESCE(p.granted_by::text, ''), p.granted_at, COALESCE(u.username, ''), COALESCE(u.email, '') FROM permissions p LEFT JOIN users u ON u.id = p.user_id
		 WHERE p.user_id = $1
         ORDER BY p.granted_at DESC`,
		req.UserId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	return &pb.ListUserPermissionsResponse{Permissions: scanPermissions(rows)}, nil
}

// scanPermissions — общая функция парсинга строк
func scanPermissions(rows *sql.Rows) []*pb.Permission {
	var perms []*pb.Permission
	for rows.Next() {
		p := &pb.Permission{Perms: &pb.Perms{}}
		var grantedAt interface{}
		err := rows.Scan(
			&p.Id, &p.UserId, &p.ResourceId, &p.ResourceType,
			&p.Perms.CanRead, &p.Perms.CanWrite, &p.Perms.CanDelete, &p.Perms.CanShare,
			&p.GrantedBy, &grantedAt,
			&p.Username, &p.Email,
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
