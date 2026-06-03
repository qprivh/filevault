package main

import (
	"context"
	"database/sql"
	"fmt"

	pb "filevault/proto/version"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type versionServer struct {
	pb.UnimplementedVersionServiceServer
	db    *sql.DB
	audit *AuditClient
}

func (s *versionServer) GetHistory(ctx context.Context, req *pb.GetHistoryRequest) (*pb.GetHistoryResponse, error) {

	rows, err := s.db.QueryContext(ctx,
		`SELECT id, version_num, uploaded_by, comment, size_bytes, created_at
		 FROM file_versions
		 WHERE file_id = $1
		 ORDER BY version_num ASC`,
		req.FileId,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	var versions []*pb.VersionInfo
	for rows.Next() {
		v := &pb.VersionInfo{}
		var createdAt interface{}
		err := rows.Scan(&v.VersionId, &v.VersionNum, &v.UploadedBy,
			&v.Comment, &v.Size, &createdAt)
		if err != nil {
			continue
		}
		if t, ok := createdAt.(interface{ String() string }); ok {
			v.CreatedAt = t.String()
		}
		versions = append(versions, v)
	}

	return &pb.GetHistoryResponse{Versions: versions}, nil
}

func (s *versionServer) RevertToVersion(ctx context.Context, req *pb.RevertRequest) (*pb.RevertResponse, error) {

	// Находим нужную версию
	var filePath, fileHash string
	var sizeBytes int64
	err := s.db.QueryRowContext(ctx,
		`SELECT file_path, file_hash, size_bytes FROM file_versions
		 WHERE file_id = $1 AND version_num = $2`,
		req.FileId, req.VersionNum,
	).Scan(&filePath, &fileHash, &sizeBytes)
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "version not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}

	// Определяем новый номер версии
	var maxVersion int32
	s.db.QueryRowContext(ctx,
		"SELECT COALESCE(MAX(version_num), 0) FROM file_versions WHERE file_id = $1",
		req.FileId,
	).Scan(&maxVersion)
	newVersion := maxVersion + 1

	// Создаём новую версию как копию старой
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO file_versions
		 (file_id, version_num, file_path, file_hash, size_bytes, uploaded_by, comment)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		req.FileId, newVersion, filePath, fileHash, sizeBytes,
		req.UserId,
		"reverted to version "+string(rune('0'+req.VersionNum)),
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to create revert version")
	}

	s.audit.Log(req.UserId, "revert", req.FileId,
		fmt.Sprintf(`{"reverted_to_version":%d,"new_version":%d}`, req.VersionNum, newVersion))

	return &pb.RevertResponse{
		Success:    true,
		NewVersion: newVersion,
	}, nil
}

func (s *versionServer) CompareVersions(ctx context.Context, req *pb.CompareRequest) (*pb.CompareResponse, error) {
	return &pb.CompareResponse{
		Diff: "compare not implemented yet",
	}, nil
}
