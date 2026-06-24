package main

import (
	"context"
	"database/sql"
	"filevault/internal/audit"

	pb "filevault/proto/conflict"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type conflictServer struct {
	pb.UnimplementedConflictServiceServer
	store ConflictStore
	audit *audit.Client
}

func validResolution(r string) bool {
	return r == "keep_mine" || r == "keep_theirs" || r == "merged"
}

func (s *conflictServer) DetectConflict(ctx context.Context, req *pb.DetectConflictRequest) (*pb.DetectConflictResponse, error) {
	if req.BasedOnVersion >= req.CurrentVersion {
		return &pb.DetectConflictResponse{Created: false}, nil
	}

	conflictID, err := s.store.InsertConflict(ctx, req.FileId, req.UserId, req.BasedOnVersion, req.CurrentVersion, req.Content, req.ContentHash)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to record conflict: %v", err)
	}

	s.audit.Log(ctx, s.store.DB(), req.UserId, "conflict_detected", req.FileId,
		`{"based_on":`+itoa(int(req.BasedOnVersion))+`,"current":`+itoa(int(req.CurrentVersion))+`}`)

	return &pb.DetectConflictResponse{ConflictId: conflictID, Created: true}, nil
}

func (s *conflictServer) GetConflict(ctx context.Context, req *pb.GetConflictRequest) (*pb.GetConflictResponse, error) {
	c, content, err := s.store.GetConflict(ctx, req.ConflictId, req.UserId)
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "conflict not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	return &pb.GetConflictResponse{Conflict: c, ConflictingContent: content}, nil
}

func (s *conflictServer) ListUserConflicts(ctx context.Context, req *pb.ListUserConflictsRequest) (*pb.ListUserConflictsResponse, error) {
	conflicts, err := s.store.ListUserConflicts(ctx, req.UserId, req.Status)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	return &pb.ListUserConflictsResponse{Conflicts: conflicts}, nil
}

func (s *conflictServer) ListFileConflicts(ctx context.Context, req *pb.ListFileConflictsRequest) (*pb.ListFileConflictsResponse, error) {
	ownerID, isDeleted, err := s.store.GetFileOwner(ctx, req.FileId)
	if err == sql.ErrNoRows || isDeleted {
		return nil, status.Error(codes.NotFound, "file not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error checking file")
	}

	if ownerID != req.UserId {
		canRead, err := s.store.CheckFileReadAccess(ctx, req.UserId, req.FileId)
		if err != nil && err != sql.ErrNoRows {
			return nil, status.Error(codes.Internal, "db error checking permissions")
		}
		if !canRead {
			return nil, status.Error(codes.PermissionDenied, "no access to this file")
		}
	}

	conflicts, err := s.store.ListFileConflicts(ctx, req.FileId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	return &pb.ListFileConflictsResponse{Conflicts: conflicts}, nil
}

func (s *conflictServer) ResolveConflict(ctx context.Context, req *pb.ResolveConflictRequest) (*pb.ResolveConflictResponse, error) {
	if !validResolution(req.Resolution) {
		return nil, status.Error(codes.InvalidArgument, "invalid resolution; must be keep_mine, keep_theirs, or merged")
	}
	if req.Resolution == "merged" && len(req.MergedContent) == 0 {
		return nil, status.Error(codes.InvalidArgument, "merged resolution requires merged_content")
	}

	ok, err := s.store.ResolveConflict(ctx, req.ConflictId, req.UserId, req.Resolution)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !ok {
		return nil, status.Error(codes.NotFound, "conflict not found or already resolved")
	}

	s.audit.Log(ctx, s.store.DB(), req.UserId, "conflict_resolved", req.ConflictId,
		`{"resolution":"`+req.Resolution+`"}`)

	return &pb.ResolveConflictResponse{Success: true, Message: "conflict resolved as " + req.Resolution}, nil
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

func (s *conflictServer) AbandonConflict(ctx context.Context, req *pb.AbandonConflictRequest) (*pb.AbandonConflictResponse, error) {
	ok, err := s.store.AbandonConflict(ctx, req.ConflictId, req.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if !ok {
		return nil, status.Error(codes.NotFound, "conflict not found or already closed")
	}

	s.audit.Log(ctx, s.store.DB(), req.UserId, "conflict_abandoned", req.ConflictId, "{}")

	return &pb.AbandonConflictResponse{Success: true, Message: "conflict abandoned"}, nil
}
