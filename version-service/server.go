package main

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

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

	// Проверяем доступ: владелец или can_read
	if err := s.checkFileAccess(ctx, req.FileId, req.UserId, "read"); err != nil {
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

	// Откат доступен владельцу или пользователю с can_write
	if err := s.checkFileAccess(ctx, req.FileId, req.UserId, "write"); err != nil {
		return nil, err
	}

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

// CompareVersions — сравнивает две версии файла по метаданным (хэш, размер, комментарий).
// Сравнение по содержимому делается через SHA-256: одинаковый хэш => контент идентичен.
func (s *versionServer) CompareVersions(ctx context.Context, req *pb.CompareRequest) (*pb.CompareResponse, error) {
	if req.VersionA == req.VersionB {
		return &pb.CompareResponse{
			Diff: fmt.Sprintf("versions are identical (both v%d)", req.VersionA),
		}, nil
	}

	type vmeta struct {
		num     int32
		hash    string
		size    int64
		comment string
		created string
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT version_num, file_hash, size_bytes, COALESCE(comment, ''), created_at
		 FROM file_versions
		 WHERE file_id = $1 AND version_num IN ($2, $3)
		 ORDER BY version_num ASC`,
		req.FileId, req.VersionA, req.VersionB,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	metas := map[int32]vmeta{}
	for rows.Next() {
		var m vmeta
		var createdAt interface{}
		if err := rows.Scan(&m.num, &m.hash, &m.size, &m.comment, &createdAt); err != nil {
			continue
		}
		if t, ok := createdAt.(interface{ String() string }); ok {
			m.created = t.String()
		}
		metas[m.num] = m
	}

	a, okA := metas[req.VersionA]
	b, okB := metas[req.VersionB]
	if !okA || !okB {
		return nil, status.Error(codes.NotFound, "one or both versions not found")
	}

	dash := func(s string) string {
		if s == "" {
			return "—"
		}
		return s
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Comparing v%d <-> v%d\n", a.num, b.num)
	if a.hash == b.hash {
		sb.WriteString("content: identical (same SHA-256)\n")
	} else {
		sb.WriteString("content: DIFFERENT\n")
		fmt.Fprintf(&sb, "  v%d sha256: %s\n", a.num, a.hash)
		fmt.Fprintf(&sb, "  v%d sha256: %s\n", b.num, b.hash)
	}
	fmt.Fprintf(&sb, "size: v%d=%d bytes, v%d=%d bytes (delta %+d)\n",
		a.num, a.size, b.num, b.size, b.size-a.size)
	fmt.Fprintf(&sb, "comment v%d: %s\n", a.num, dash(a.comment))
	fmt.Fprintf(&sb, "comment v%d: %s\n", b.num, dash(b.comment))

	return &pb.CompareResponse{Diff: sb.String()}, nil
}

// checkFileAccess — проверяет, что пользователь имеет доступ к файлу.
// action: "read" | "write"
func (s *versionServer) checkFileAccess(ctx context.Context, fileID, userID, action string) error {
	var allowed bool
	var query string
	switch action {
	case "read":
		query = `SELECT EXISTS(
			SELECT 1 FROM files WHERE id = $1 AND owner_id = $2 AND is_deleted = false
			UNION
			SELECT 1 FROM permissions WHERE resource_id = $1 AND user_id = $2 AND can_read = true
		)`
	case "write":
		query = `SELECT EXISTS(
			SELECT 1 FROM files WHERE id = $1 AND owner_id = $2 AND is_deleted = false
			UNION
			SELECT 1 FROM permissions WHERE resource_id = $1 AND user_id = $2 AND can_write = true
		)`
	default:
		return status.Error(codes.InvalidArgument, "unknown action")
	}
	err := s.db.QueryRowContext(ctx, query, fileID, userID).Scan(&allowed)
	if err != nil {
		return status.Error(codes.Internal, "db error")
	}
	if !allowed {
		return status.Error(codes.PermissionDenied, "access denied")
	}
	return nil
}
