package main

import (
	"context"
	"database/sql"
	"filevault/internal/audit"
	"filevault/internal/authz"
	"os"
	"path/filepath"

	pb "filevault/proto/file"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// FileStore defines the data access interface for file operations.
// Implementations: postgresStore (production), sqlmock (tests).
type FileStore interface {
	DB() *sql.DB
	BeginTx(ctx context.Context) (*sql.Tx, error)

	// Upload flow
	CheckTeamMember(ctx context.Context, teamID, userID string) (string, error)
	AcquireLock(ctx context.Context, tx *sql.Tx, lockKey int64) error
	HashBelongsToDeletedFile(ctx context.Context, tx *sql.Tx, hash string) (bool, error)
	FindByHash(ctx context.Context, tx *sql.Tx, hash string) (path, existingHash string, err error)
	FindByID(ctx context.Context, tx *sql.Tx, fileID string) (id, ownerID string, err error)
	FindByName(ctx context.Context, tx *sql.Tx, filename, userID, teamID string) (id, ownerID string, found bool, err error)
	GetLastVersion(ctx context.Context, tx *sql.Tx, fileID string) (versionNum int32, fileHash string, err error)
	InsertFile(ctx context.Context, tx *sql.Tx, filename, ownerID string) (fileID string, err error)
	InsertVersion(ctx context.Context, tx *sql.Tx, fileID string, versionNum int32, filePath, fileHash string, sizeBytes int64, uploadedBy, comment string) error
	LinkToTeam(ctx context.Context, tx *sql.Tx, teamID, fileID, addedBy string) error
	FindDuplicateName(ctx context.Context, tx *sql.Tx, hash string) (name string, err error)

	// GetFile
	GetLatestFile(ctx context.Context, fileID string) (filename, filePath, fileHash string, versionNum int32, err error)

	// DeleteFile
	DeleteFileCheck(ctx context.Context, tx *sql.Tx, fileID, userID string) (bool, error)
	SoftDelete(ctx context.Context, tx *sql.Tx, fileID string) error

	// ListFiles
	ListPersonalFiles(ctx context.Context, userID string) ([]*pb.FileInfo, error)
	ListTeamFiles(ctx context.Context, teamID string) ([]*pb.FileInfo, error)

	// ListSharedFiles
	ListSharedFiles(ctx context.Context, userID string) ([]*pb.SharedFileInfo, error)

	// ListFileTeams
	ListFileTeams(ctx context.Context, fileID string) ([]*pb.FileTeam, error)

	// File storage
	SaveFileContent(storageRoot, hash, filename string, content []byte) (string, error)
	RemoveFile(path string) error
}

// postgresStore implements FileStore against a real PostgreSQL database.
type postgresStore struct {
	db          *sql.DB
	storageRoot string
	audit       *audit.Client
	authz       *authz.Checker
}

func newStore(db *sql.DB, storageRoot string, auditClient *audit.Client, authzChecker *authz.Checker) FileStore {
	return &postgresStore{
		db:          db,
		storageRoot: storageRoot,
		audit:       auditClient,
		authz:       authzChecker,
	}
}

func (s *postgresStore) DB() *sql.DB {
	return s.db
}

func (s *postgresStore) BeginTx(ctx context.Context) (*sql.Tx, error) {
	return s.db.BeginTx(ctx, nil)
}

func (s *postgresStore) CheckTeamMember(ctx context.Context, teamID, userID string) (string, error) {
	var role string
	err := s.db.QueryRowContext(ctx,
		`SELECT role FROM team_members WHERE team_id = $1 AND user_id = $2`,
		teamID, userID,
	).Scan(&role)
	return role, err
}

func (s *postgresStore) AcquireLock(ctx context.Context, tx *sql.Tx, lockKey int64) error {
	_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", lockKey)
	return err
}

func (s *postgresStore) HashBelongsToDeletedFile(ctx context.Context, tx *sql.Tx, hash string) (bool, error) {
	var fileID string
	err := tx.QueryRowContext(ctx,
		`SELECT fv.file_id FROM file_versions fv
		 JOIN files f ON f.id = fv.file_id AND f.is_deleted = true
		 WHERE fv.file_hash = $1 LIMIT 1`, hash,
	).Scan(&fileID)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return fileID != "", err
}

func (s *postgresStore) FindByHash(ctx context.Context, tx *sql.Tx, hash string) (string, string, error) {
	var path, existingHash string
	err := tx.QueryRowContext(ctx,
		"SELECT file_path, file_hash FROM file_versions WHERE file_hash = $1 LIMIT 1",
		hash,
	).Scan(&path, &existingHash)
	return path, existingHash, err
}

func (s *postgresStore) FindByID(ctx context.Context, tx *sql.Tx, fileID string) (string, string, error) {
	var id, ownerID string
	err := tx.QueryRowContext(ctx,
		`SELECT id, owner_id FROM files WHERE id = $1 AND is_deleted = false`,
		fileID,
	).Scan(&id, &ownerID)
	return id, ownerID, err
}

func (s *postgresStore) FindByName(ctx context.Context, tx *sql.Tx, filename, userID, teamID string) (string, string, bool, error) {
	var id, ownerID string
	var err error
	if teamID != "" {
		err = tx.QueryRowContext(ctx,
			`SELECT f.id, f.owner_id FROM files f
			 WHERE f.name = $1 AND f.is_deleted = false
			   AND (
			     f.owner_id = $2
			     OR EXISTS (SELECT 1 FROM team_file_links tfl WHERE tfl.file_id = f.id AND tfl.team_id = $3)
			     OR EXISTS (SELECT 1 FROM permissions p WHERE p.resource_id = f.id AND p.user_id = $2 AND p.resource_type = 'file' AND p.can_write = true)
			   )
			 ORDER BY (f.owner_id = $2) DESC, f.created_at ASC
			 LIMIT 1`,
			filename, userID, teamID,
		).Scan(&id, &ownerID)
	} else {
		err = tx.QueryRowContext(ctx,
			`SELECT f.id, f.owner_id FROM files f
			 WHERE f.name = $1 AND f.is_deleted = false
			   AND (f.owner_id = $2 OR EXISTS (
			     SELECT 1 FROM permissions p WHERE p.resource_id = f.id AND p.user_id = $2 AND p.resource_type = 'file' AND p.can_write = true
			   ))
			 ORDER BY (f.owner_id = $2) DESC
			 LIMIT 1`,
			filename, userID,
		).Scan(&id, &ownerID)
	}
	if err == sql.ErrNoRows {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return id, ownerID, true, nil
}

func (s *postgresStore) GetLastVersion(ctx context.Context, tx *sql.Tx, fileID string) (int32, string, error) {
	var versionNum int32
	var fileHash string
	err := tx.QueryRowContext(ctx,
		`SELECT version_num, file_hash FROM file_versions
		 WHERE file_id = $1
		 ORDER BY version_num DESC LIMIT 1`,
		fileID,
	).Scan(&versionNum, &fileHash)
	return versionNum, fileHash, err
}

func (s *postgresStore) InsertFile(ctx context.Context, tx *sql.Tx, filename, ownerID string) (string, error) {
	var fileID string
	err := tx.QueryRowContext(ctx,
		`INSERT INTO files (name, owner_id) VALUES ($1, $2) RETURNING id`,
		filename, ownerID,
	).Scan(&fileID)
	return fileID, err
}

func (s *postgresStore) InsertVersion(ctx context.Context, tx *sql.Tx, fileID string, versionNum int32, filePath, fileHash string, sizeBytes int64, uploadedBy, comment string) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO file_versions (file_id, version_num, file_path, file_hash, size_bytes, uploaded_by, comment)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		fileID, versionNum, filePath, fileHash, sizeBytes, uploadedBy, comment,
	)
	return err
}

func (s *postgresStore) LinkToTeam(ctx context.Context, tx *sql.Tx, teamID, fileID, addedBy string) error {
	if teamID == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO team_file_links (team_id, file_id, added_by) VALUES ($1, $2, $3)
		 ON CONFLICT DO NOTHING`,
		teamID, fileID, addedBy,
	)
	return err
}

func (s *postgresStore) GetLatestFile(ctx context.Context, fileID string) (string, string, string, int32, error) {
	var filename, filePath, fileHash string
	var versionNum int32
	err := s.db.QueryRowContext(ctx,
		`SELECT f.name, fv.file_path, fv.file_hash, fv.version_num
		 FROM files f
		 JOIN file_versions fv ON fv.file_id = f.id
		 WHERE f.id = $1 AND f.is_deleted = false
		 ORDER BY fv.version_num DESC LIMIT 1`,
		fileID,
	).Scan(&filename, &filePath, &fileHash, &versionNum)
	return filename, filePath, fileHash, versionNum, err
}

func (s *postgresStore) SoftDelete(ctx context.Context, tx *sql.Tx, fileID string) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE files SET is_deleted = true, updated_at = NOW() WHERE id = $1`,
		fileID,
	)
	return err
}

func (s *postgresStore) ListPersonalFiles(ctx context.Context, userID string) ([]*pb.FileInfo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT f.id, f.name, fv.version_num, fv.size_bytes, f.owner_id
		 FROM files f
		 JOIN file_versions fv ON fv.file_id = f.id
		 WHERE f.owner_id = $1 AND f.is_deleted = false
		   AND fv.version_num = (SELECT MAX(version_num) FROM file_versions WHERE file_id = f.id)
		 ORDER BY f.created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []*pb.FileInfo
	for rows.Next() {
		f := &pb.FileInfo{}
		var ver, size interface{}
		if err := rows.Scan(&f.FileId, &f.Filename, &ver, &size, &f.OwnerId); err != nil {
			continue
		}
		if v, ok := ver.(int64); ok {
			f.Version = int32(v)
		}
		if s, ok := size.(int64); ok {
			f.Size = s
		}
		files = append(files, f)
	}
	return files, nil
}

func (s *postgresStore) ListTeamFiles(ctx context.Context, teamID string) ([]*pb.FileInfo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT f.id, f.name, fv.version_num, fv.size_bytes, f.owner_id
		 FROM files f
		 JOIN team_file_links tfl ON tfl.file_id = f.id
		 JOIN file_versions fv ON fv.file_id = f.id
		 WHERE tfl.team_id = $1 AND f.is_deleted = false
		   AND fv.version_num = (SELECT MAX(version_num) FROM file_versions WHERE file_id = f.id)
		 ORDER BY tfl.added_at DESC`,
		teamID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []*pb.FileInfo
	for rows.Next() {
		f := &pb.FileInfo{}
		if err := rows.Scan(&f.FileId, &f.Filename, &f.Version, &f.Size, &f.OwnerId); err != nil {
			continue
		}
		files = append(files, f)
	}
	return files, nil
}

func (s *postgresStore) ListSharedFiles(ctx context.Context, userID string) ([]*pb.SharedFileInfo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT f.id, f.name, COALESCE(fv.version_num, 0), COALESCE(fv.size_bytes, 0),
		        f.owner_id, u.email, p.can_read, p.can_write, p.can_delete, p.can_share
		 FROM permissions p
		 JOIN files f ON f.id = p.resource_id AND f.is_deleted = false
		 JOIN users u ON u.id = f.owner_id
		 LEFT JOIN LATERAL (
		   SELECT version_num, size_bytes FROM file_versions
		   WHERE file_id = f.id ORDER BY version_num DESC LIMIT 1
		 ) fv ON true
		 WHERE p.user_id = $1 AND p.resource_type = 'file' AND p.can_read = true
		 ORDER BY f.updated_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []*pb.SharedFileInfo
	for rows.Next() {
		f := &pb.SharedFileInfo{}
		if err := rows.Scan(&f.FileId, &f.Filename, &f.Version, &f.Size, &f.OwnerId,
			&f.OwnerName, &f.CanRead, &f.CanWrite, &f.CanDelete, &f.CanShare); err != nil {
			continue
		}
		files = append(files, f)
	}
	return files, nil
}

func (s *postgresStore) FindDuplicateName(ctx context.Context, tx *sql.Tx, hash string) (string, error) {
	var name string
	err := tx.QueryRowContext(ctx,
		`SELECT f.name FROM files f JOIN file_versions fv ON fv.file_id = f.id WHERE fv.file_hash = $1 AND f.is_deleted = false LIMIT 1`,
		hash,
	).Scan(&name)
	return name, err
}

func (s *postgresStore) DeleteFileCheck(ctx context.Context, tx *sql.Tx, fileID, userID string) (bool, error) {
	res, err := tx.ExecContext(ctx,
		`UPDATE files SET is_deleted = true, updated_at = NOW()
		 WHERE id = $1 AND is_deleted = false
		   AND (owner_id = $2 OR EXISTS (
		     SELECT 1 FROM team_file_links tfl
		     JOIN team_members tm ON tm.team_id = tfl.team_id
		     WHERE tfl.file_id = files.id AND tm.user_id = $2 AND tm.role = 'admin'
		   ))`,
		fileID, userID,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *postgresStore) ListFileTeams(ctx context.Context, fileID string) ([]*pb.FileTeam, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT t.id, t.name, tfl.added_at, COALESCE(u.username, '')
		 FROM team_file_links tfl
		 JOIN teams t ON t.id = tfl.team_id
		 LEFT JOIN users u ON u.id = tfl.added_by
		 WHERE tfl.file_id = $1
		 ORDER BY tfl.added_at DESC`,
		fileID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var teams []*pb.FileTeam
	for rows.Next() {
		t := &pb.FileTeam{}
		var addedAt interface{}
		if err := rows.Scan(&t.TeamId, &t.TeamName, &addedAt, &t.AddedBy); err != nil {
			continue
		}
		if a, ok := addedAt.(interface{ String() string }); ok {
			t.AddedAt = a.String()
		}
		teams = append(teams, t)
	}
	return teams, nil
}

func (s *postgresStore) IsDeleted(ctx context.Context, fileID string) (bool, error) {
	var isDeleted bool
	err := s.db.QueryRowContext(ctx,
		`SELECT is_deleted FROM files WHERE id = $1`,
		fileID,
	).Scan(&isDeleted)
	return isDeleted, err
}

func (s *postgresStore) SaveFileContent(storageRoot, hash, filename string, content []byte) (string, error) {
	ext := filepath.Ext(filename)
	dir := filepath.Join(storageRoot, hash[:2])
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", status.Error(codes.Internal, "failed to create storage dir")
	}
	filePath := filepath.Join(dir, hash+ext)
	if err := os.WriteFile(filePath, content, 0644); err != nil {
		return "", status.Error(codes.Internal, "failed to write file")
	}
	return filePath, nil
}

func (s *postgresStore) RemoveFile(path string) error {
	return os.Remove(path)
}
