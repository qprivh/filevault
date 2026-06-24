package main

import (
	"context"
	"database/sql"
	"filevault/internal/audit"
	"filevault/internal/authz"
	"fmt"
	"os"

	pb "filevault/proto/version"

	"github.com/sergi/go-diff/diffmatchpatch"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type versionServer struct {
	pb.UnimplementedVersionServiceServer
	store VersionStore
	audit *audit.Client
	authz *authz.Checker
}

func (s *versionServer) checkFileAccess(ctx context.Context, fileID, userID string, needWrite bool) error {
	if s.authz == nil {
		return nil // no authz — test mode
	}
	return s.authz.CheckFileAccess(ctx, fileID, userID, needWrite)
}

func (s *versionServer) GetHistory(ctx context.Context, req *pb.GetHistoryRequest) (*pb.GetHistoryResponse, error) {
	if err := s.checkFileAccess(ctx, req.FileId, req.UserId, false); err != nil {
		return nil, err
	}

	versions, err := s.store.GetFileVersions(ctx, req.FileId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}

	return &pb.GetHistoryResponse{Versions: versions}, nil
}

func (s *versionServer) RevertToVersion(ctx context.Context, req *pb.RevertRequest) (*pb.RevertResponse, error) {
	if err := s.checkFileAccess(ctx, req.FileId, req.UserId, true); err != nil {
		return nil, err
	}

	tx, err := s.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to begin transaction")
	}
	defer tx.Rollback()

	var filePath, fileHash string
	var sizeBytes int64
	err = tx.QueryRowContext(ctx,
		`SELECT file_path, file_hash, size_bytes FROM file_versions WHERE file_id = $1 AND version_num = $2`,
		req.FileId, req.VersionNum,
	).Scan(&filePath, &fileHash, &sizeBytes)
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "version not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}

	newVersion, err := s.store.GetMaxVersion(ctx, tx, req.FileId)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	newVersion++

	if err := s.store.InsertVersion(ctx, tx, req.FileId, newVersion, filePath, fileHash, sizeBytes, req.UserId,
		fmt.Sprintf("reverted to version %d", req.VersionNum)); err != nil {
		return nil, status.Error(codes.Internal, "failed to create revert version")
	}

	s.audit.LogTx(ctx, tx, req.UserId, "revert", req.FileId,
		fmt.Sprintf(`{"reverted_to_version":%d,"new_version":%d}`, req.VersionNum, newVersion))

	if err := tx.Commit(); err != nil {
		return nil, status.Error(codes.Internal, "failed to commit revert transaction")
	}

	return &pb.RevertResponse{
		Success:    true,
		NewVersion: newVersion,
	}, nil
}

func (s *versionServer) CompareVersions(ctx context.Context, req *pb.CompareRequest) (*pb.CompareResponse, error) {
	if err := s.checkFileAccess(ctx, req.FileId, req.UserId, false); err != nil {
		return nil, err
	}

	pathA, err := s.store.GetVersionPath(ctx, req.FileId, req.VersionA)
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "version A not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}

	pathB, err := s.store.GetVersionPath(ctx, req.FileId, req.VersionB)
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "version B not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}

	rawA, err := os.ReadFile(pathA)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to read version A content")
	}
	rawB, err := os.ReadFile(pathB)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to read version B content")
	}

	dmp := diffmatchpatch.New()
	diffs := dmp.DiffMain(string(rawA), string(rawB), true)
	diffText := dmp.DiffPrettyText(diffs)

	return &pb.CompareResponse{Diff: diffText}, nil
}
