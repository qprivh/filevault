package main

import (
	"context"

	pb "filevault/proto/audit"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type auditServer struct {
	pb.UnimplementedAuditServiceServer
	store AuditStore
}

func (s *auditServer) LogAction(ctx context.Context, req *pb.LogActionRequest) (*pb.LogActionResponse, error) {
	var resourceID *string
	if req.ResourceId != "" {
		resourceID = &req.ResourceId
	}
	var ipAddress *string
	if req.IpAddress != "" {
		ipAddress = &req.IpAddress
	}

	details := req.Details
	if details == "" {
		details = "{}"
	}

	logID, err := s.store.InsertLog(ctx, req.UserId, req.Action, resourceID, ipAddress, details)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to log action: %v", err)
	}

	return &pb.LogActionResponse{LogId: logID, Success: true}, nil
}

func (s *auditServer) GetUserLogs(ctx context.Context, req *pb.GetUserLogsRequest) (*pb.GetUserLogsResponse, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}

	logs, err := s.store.GetUserLogs(ctx, req.UserId, limit)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	return &pb.GetUserLogsResponse{Logs: logs}, nil
}

func (s *auditServer) GetResourceLogs(ctx context.Context, req *pb.GetResourceLogsRequest) (*pb.GetResourceLogsResponse, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}

	logs, err := s.store.GetResourceLogs(ctx, req.ResourceId, limit)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	return &pb.GetResourceLogsResponse{Logs: logs}, nil
}

func (s *auditServer) QueryLogs(ctx context.Context, req *pb.QueryLogsRequest) (*pb.QueryLogsResponse, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}

	logs, err := s.store.QueryLogs(ctx, req.UserId, req.Action, req.ResourceId, limit)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	return &pb.QueryLogsResponse{Logs: logs, Total: int32(len(logs))}, nil
}
