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

// checkFileAccess — проверяет что user имеет доступ к файлу.
// Если needWrite=true, требуется can_write. Иначе достаточно can_read.
// Owner всегда имеет полный доступ.
func (s *versionServer) checkFileAccess(ctx context.Context, fileID, userID string, needWrite bool) error {
	var ownerID string
	var teamID sql.NullString
	var isDeleted bool
	err := s.db.QueryRowContext(ctx,
		`SELECT owner_id, team_id, is_deleted FROM files WHERE id = $1`,
		fileID,
	).Scan(&ownerID, &teamID, &isDeleted)
	if err == sql.ErrNoRows {
		return status.Error(codes.NotFound, "file not found")
	}
	if err != nil {
		return status.Error(codes.Internal, "db error checking file")
	}
	if isDeleted {
		return status.Error(codes.NotFound, "file not found")
	}
	if ownerID == userID {
		return nil // owner — полный доступ
	}

	// Team-linked file — check membership in ANY team this file is linked to
	{
		var role string
		err := s.db.QueryRowContext(ctx,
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
			return status.Error(codes.Internal, "db error checking team membership")
		}
		// fall through to permissions
	}

	// Personal share через permissions
	var canRead, canWrite bool
	err = s.db.QueryRowContext(ctx,
		`SELECT can_read, can_write FROM permissions
		 WHERE user_id = $1 AND resource_id = $2 AND resource_type = 'file'`,
		userID, fileID,
	).Scan(&canRead, &canWrite)
	if err == sql.ErrNoRows {
		return status.Error(codes.PermissionDenied, "no access to this file")
	}
	if err != nil {
		return status.Error(codes.Internal, "db error checking permissions")
	}

	if needWrite && !canWrite {
		return status.Error(codes.PermissionDenied, "write access required")
	}
	if !needWrite && !canRead {
		return status.Error(codes.PermissionDenied, "read access required")
	}
	return nil
}
func (s *versionServer) GetHistory(ctx context.Context, req *pb.GetHistoryRequest) (*pb.GetHistoryResponse, error) {
	// 0.3 — проверка доступа
	if err := s.checkFileAccess(ctx, req.FileId, req.UserId, false); err != nil {
		return nil, err
	}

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
	// 0.3 — проверка доступа (нужны права на запись)
	if err := s.checkFileAccess(ctx, req.FileId, req.UserId, true); err != nil {
		return nil, err
	}

	// Берём данные из старой версии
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
		fmt.Sprintf("reverted to version %d", req.VersionNum),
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
