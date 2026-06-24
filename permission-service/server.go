package main

import (
	"context"
	"database/sql"
	"filevault/internal/audit"
	"fmt"

	pb "filevault/proto/permission"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type permissionServer struct {
	pb.UnimplementedPermissionServiceServer
	store PermissionStore
	audit *audit.Client
}

func validResourceType(t string) bool {
	return t == "file" || t == "folder"
}

func validAction(a string) bool {
	return a == "read" || a == "write" || a == "delete" || a == "share"
}

func (s *permissionServer) GrantPermission(ctx context.Context, req *pb.GrantPermissionRequest) (*pb.GrantPermissionResponse, error) {
	if !validResourceType(req.ResourceType) {
		return nil, status.Error(codes.InvalidArgument, "invalid resource_type; must be 'file' or 'folder'")
	}
	if req.Perms == nil {
		return nil, status.Error(codes.InvalidArgument, "perms required")
	}

	authorized, err := s.store.IsOwnerOrCanShare(ctx, req.GrantedBy, req.ResourceId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !authorized {
		return nil, status.Error(codes.PermissionDenied, "you cannot grant permissions on this resource")
	}

	permID, err := s.store.InsertPermission(ctx, req)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to grant: %v", err)
	}

	s.audit.Log(ctx, s.store.DB(), req.GrantedBy, "permission_grant", req.ResourceId,
		fmt.Sprintf(`{"user":"%s","resource_type":"%s","perms":{"read":%t,"write":%t,"delete":%t,"share":%t}}`,
			req.UserId, req.ResourceType,
			req.Perms.CanRead, req.Perms.CanWrite, req.Perms.CanDelete, req.Perms.CanShare))

	return &pb.GrantPermissionResponse{Id: permID, Success: true}, nil
}

func (s *permissionServer) RevokePermission(ctx context.Context, req *pb.RevokePermissionRequest) (*pb.RevokePermissionResponse, error) {
	authorized, err := s.store.IsOwnerOrCanShare(ctx, req.RevokedBy, req.ResourceId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !authorized {
		return nil, status.Error(codes.PermissionDenied, "you cannot revoke permissions on this resource")
	}

	ok, err := s.store.DeletePermission(ctx, req.UserId, req.ResourceId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !ok {
		return nil, status.Error(codes.NotFound, "permission not found")
	}

	s.audit.Log(ctx, s.store.DB(), req.RevokedBy, "permission_revoke", req.ResourceId,
		fmt.Sprintf(`{"user":"%s"}`, req.UserId))

	return &pb.RevokePermissionResponse{Success: true, Message: "permission revoked"}, nil
}

func (s *permissionServer) CheckPermission(ctx context.Context, req *pb.CheckPermissionRequest) (*pb.CheckPermissionResponse, error) {
	if !validAction(req.Action) {
		return nil, status.Error(codes.InvalidArgument, "invalid action; must be read/write/delete/share")
	}

	isOwner, err := s.store.IsOwner(ctx, req.UserId, req.ResourceId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if isOwner {
		return &pb.CheckPermissionResponse{Allowed: true}, nil
	}

	canRead, canWrite, canDelete, canShare, err := s.store.GetPermission(ctx, req.UserId, req.ResourceId)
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

func (s *permissionServer) UpdatePermission(ctx context.Context, req *pb.UpdatePermissionRequest) (*pb.UpdatePermissionResponse, error) {
	if req.Perms == nil {
		return nil, status.Error(codes.InvalidArgument, "perms required")
	}

	authorized, err := s.store.IsOwnerOrCanShare(ctx, req.UpdatedBy, req.ResourceId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !authorized {
		return nil, status.Error(codes.PermissionDenied, "not authorized to update permissions")
	}

	ok, err := s.store.UpdatePermission(ctx, req)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !ok {
		return nil, status.Error(codes.NotFound, "permission not found")
	}

	s.audit.Log(ctx, s.store.DB(), req.UpdatedBy, "permission_update", req.ResourceId,
		fmt.Sprintf(`{"user":"%s"}`, req.UserId))

	return &pb.UpdatePermissionResponse{Success: true, Message: "permission updated"}, nil
}

func (s *permissionServer) ListResourcePermissions(ctx context.Context, req *pb.ListResourcePermissionsRequest) (*pb.ListResourcePermissionsResponse, error) {
	authorized, err := s.store.IsOwnerOrCanShare(ctx, req.RequesterId, req.ResourceId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !authorized {
		return nil, status.Error(codes.PermissionDenied, "not authorized to view permissions")
	}

	perms, err := s.store.ListResourcePermissions(ctx, req.ResourceId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	return &pb.ListResourcePermissionsResponse{Permissions: perms}, nil
}

func (s *permissionServer) ListUserPermissions(ctx context.Context, req *pb.ListUserPermissionsRequest) (*pb.ListUserPermissionsResponse, error) {
	perms, err := s.store.ListUserPermissions(ctx, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	return &pb.ListUserPermissionsResponse{Permissions: perms}, nil
}
