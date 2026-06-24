package main

import (
	"context"
	"database/sql"

	pb "filevault/proto/version"
)

type VersionStore interface {
	DB() *sql.DB

	// GetHistory
	GetFileVersions(ctx context.Context, fileID string) ([]*pb.VersionInfo, error)

	// RevertToVersion
	GetVersionPath(ctx context.Context, fileID string, versionNum int32) (filePath string, err error)
	GetMaxVersion(ctx context.Context, tx *sql.Tx, fileID string) (int32, error)
	InsertVersion(ctx context.Context, tx *sql.Tx, fileID string, versionNum int32, filePath, fileHash string, sizeBytes int64, uploadedBy, comment string) error
}

type postgresVersionStore struct {
	db *sql.DB
}

func newVersionStore(db *sql.DB) VersionStore {
	return &postgresVersionStore{db: db}
}

func (s *postgresVersionStore) DB() *sql.DB { return s.db }

func (s *postgresVersionStore) GetFileVersions(ctx context.Context, fileID string) ([]*pb.VersionInfo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT fv.id, fv.version_num, fv.uploaded_by, COALESCE(u.email, ''), fv.comment, fv.size_bytes, fv.created_at
		 FROM file_versions fv
		 LEFT JOIN users u ON u.id = fv.uploaded_by
		 WHERE fv.file_id = $1
		 ORDER BY fv.version_num ASC`,
		fileID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var versions []*pb.VersionInfo
	for rows.Next() {
		v := &pb.VersionInfo{}
		var createdAt interface{}
		if err := rows.Scan(&v.VersionId, &v.VersionNum, &v.UploadedBy, &v.UploaderEmail, &v.Comment, &v.Size, &createdAt); err != nil {
			continue
		}
		if t, ok := createdAt.(interface{ String() string }); ok {
			v.CreatedAt = t.String()
		}
		versions = append(versions, v)
	}
	return versions, nil
}

func (s *postgresVersionStore) GetVersionPath(ctx context.Context, fileID string, versionNum int32) (string, error) {
	var filePath string
	err := s.db.QueryRowContext(ctx,
		`SELECT file_path FROM file_versions WHERE file_id = $1 AND version_num = $2`,
		fileID, versionNum,
	).Scan(&filePath)
	return filePath, err
}

func (s *postgresVersionStore) GetMaxVersion(ctx context.Context, tx *sql.Tx, fileID string) (int32, error) {
	var maxVersion int32
	err := tx.QueryRowContext(ctx,
		"SELECT COALESCE(MAX(version_num), 0) FROM file_versions WHERE file_id = $1",
		fileID,
	).Scan(&maxVersion)
	return maxVersion, err
}

func (s *postgresVersionStore) InsertVersion(ctx context.Context, tx *sql.Tx, fileID string, versionNum int32, filePath, fileHash string, sizeBytes int64, uploadedBy, comment string) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO file_versions (file_id, version_num, file_path, file_hash, size_bytes, uploaded_by, comment)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		fileID, versionNum, filePath, fileHash, sizeBytes, uploadedBy, comment,
	)
	return err
}
