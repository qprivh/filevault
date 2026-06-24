package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"filevault/internal/audit"
	"filevault/internal/authz"
	"os"
	"path/filepath"
	"testing"

	pb "filevault/proto/file"

	"github.com/DATA-DOG/go-sqlmock"
)

// newTestFileServer creates a fileServer backed by a mock DB and a real Store.
// Tests inject sqlmock expectations directly, and the Store delegates to the same db.
func newTestFileServer(db *sql.DB, storageRoot string, authzCheck *authz.Checker) *fileServer {
	if authzCheck == nil {
		authzCheck = authz.NewChecker(db)
	}
	return &fileServer{
		store:       newStore(db, storageRoot, audit.NewClient(), authzCheck),
		storageRoot: storageRoot,
		audit:       audit.NewClient(),
		authz:       authzCheck,
	}
}

func expectUploadStart(mock sqlmock.Sqlmock) {
	mock.ExpectBegin()
	mock.ExpectExec("SELECT pg_advisory_xact_lock").
		WillReturnResult(sqlmock.NewResult(0, 0))
}

func TestUploadFile_EmptyContent(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	expectUploadStart(mock)
	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT f\.id, f\.owner_id FROM files f`).
		WithArgs("empty.txt", "user-1").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("empty-file-id"))
	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	server := newTestFileServer(db, t.TempDir(), nil)
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "empty.txt", Content: []byte{}, UserId: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "created" {
		t.Errorf("expected 'created', got '%s'", resp.Status)
	}
}

func TestUploadFile_LargeContent(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	largeContent := make([]byte, 1024*1024)
	for i := range largeContent {
		largeContent[i] = byte(i % 256)
	}

	expectUploadStart(mock)
	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT f\.id, f\.owner_id FROM files f`).
		WithArgs("large.bin", "user-1").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("large-file-id"))
	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	server := newTestFileServer(db, t.TempDir(), nil)
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "large.bin", Content: largeContent, UserId: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "created" {
		t.Errorf("expected 'created', got '%s'", resp.Status)
	}
}

func TestGetFile_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "stored.txt")
	os.WriteFile(filePath, []byte("file content here"), 0644)

	// checkFileAccess: SELECT owner_id, team_id, is_deleted FROM files
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files`).
		WithArgs("file-uuid").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).
			AddRow("user-uuid", false))

	// Main GetFile query
	mock.ExpectQuery("SELECT f.name, fv.file_path, fv.file_hash, fv.version_num").
		WillReturnRows(sqlmock.NewRows([]string{"name", "file_path", "file_hash", "version_num"}).
			AddRow("stored.txt", filePath, "7d594931e105664087bbb65fb6ba5358fdcb5636e4c8415583313d34a448144b", 1))

	server := newTestFileServer(db, tmpDir, authz.NewChecker(db))
	resp, err := server.GetFile(context.Background(), &pb.GetFileRequest{
		FileId: "file-uuid", UserId: "user-uuid",
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Content) != "file content here" {
		t.Errorf("wrong content")
	}
}
func TestGetFile_NotFound(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectQuery("SELECT f.name, fv.file_path, fv.file_hash, fv.version_num").
		WillReturnError(sql.ErrNoRows)
	server := newTestFileServer(db, t.TempDir(), nil)
	_, err := server.GetFile(context.Background(), &pb.GetFileRequest{
		FileId: "nonexistent", UserId: "user-uuid",
	})
	if err == nil {
		t.Error("expected not found")
	}
}

func TestDeleteFile_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// authz: user is owner
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-uuid").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("owner-uuid", false))

	mock.ExpectBegin()
	mock.ExpectExec("UPDATE files SET is_deleted").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO audit_outbox").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	server := newTestFileServer(db, t.TempDir(), nil)
	resp, err := server.DeleteFile(context.Background(), &pb.DeleteFileRequest{
		FileId: "file-uuid", UserId: "owner-uuid",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Success {
		t.Error("expected success")
	}
}

func TestDeleteFile_NotOwner(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE files SET is_deleted").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()
	server := newTestFileServer(db, t.TempDir(), nil)
	_, err := server.DeleteFile(context.Background(), &pb.DeleteFileRequest{
		FileId: "file-uuid", UserId: "not-owner",
	})
	if err == nil {
		t.Error("expected error")
	}
}

func TestListFiles_Empty(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectQuery("SELECT f.id, f.name, fv.version_num").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "version_num", "size_bytes", "owner_id"}))
	server := newTestFileServer(db, t.TempDir(), nil)
	resp, _ := server.ListFiles(context.Background(), &pb.ListFilesRequest{UserId: "user-uuid"})
	if len(resp.Files) != 0 {
		t.Errorf("expected 0, got %d", len(resp.Files))
	}
}

func TestListFiles_WithFiles(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectQuery("SELECT f.id, f.name, fv.version_num").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "version_num", "size_bytes", "owner_id"}).
			AddRow("f1", "doc.pdf", 1, 1024, "user-uuid").
			AddRow("f2", "image.png", 2, 2048, "user-uuid"))
	server := newTestFileServer(db, t.TempDir(), nil)
	resp, _ := server.ListFiles(context.Background(), &pb.ListFilesRequest{UserId: "user-uuid"})
	if len(resp.Files) != 2 {
		t.Errorf("expected 2, got %d", len(resp.Files))
	}
}

// === CASE 1: same name + same hash → duplicate ===
func TestUploadFile_Case1_DuplicateRejected(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	content := []byte("same content")
	hashBytes := sha256.Sum256(content)
	realHash := hex.EncodeToString(hashBytes[:])

	expectUploadStart(mock)
	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnRows(sqlmock.NewRows([]string{"file_path", "file_hash"}).
			AddRow("/storage/a/x.txt", realHash))
	mock.ExpectQuery(`SELECT f\.id, f\.owner_id FROM files f`).
		WithArgs("doc.txt", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "owner_id"}).
			AddRow("existing-file", "user-1"))
	mock.ExpectQuery("SELECT version_num, file_hash FROM file_versions").
		WithArgs("existing-file").
		WillReturnRows(sqlmock.NewRows([]string{"version_num", "file_hash"}).
			AddRow(2, realHash))
	mock.ExpectCommit()

	server := newTestFileServer(db, t.TempDir(), nil)
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "doc.txt", Content: content, UserId: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "duplicate" {
		t.Errorf("expected duplicate, got %s", resp.Status)
	}
}

// === CASE 2: same name + different hash → new version ===
func TestUploadFile_Case2_NewVersion(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	expectUploadStart(mock)
	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT f\.id, f\.owner_id FROM files f`).
		WithArgs("doc.txt", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "owner_id"}).
			AddRow("existing-file", "user-1"))
	mock.ExpectQuery("SELECT version_num, file_hash FROM file_versions").
		WithArgs("existing-file").
		WillReturnRows(sqlmock.NewRows([]string{"version_num", "file_hash"}).
			AddRow(2, "old-hash"))
	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	server := newTestFileServer(db, t.TempDir(), nil)
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "doc.txt", Content: []byte("new"), UserId: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "new_version" {
		t.Errorf("expected new_version, got %s", resp.Status)
	}
}

// === CASE 3: different name + same hash → content_exists ===
func TestUploadFile_Case3_ContentExists(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	existingPath := t.TempDir() + "/existing.txt"
	os.WriteFile(existingPath, []byte("dup"), 0644)

	expectUploadStart(mock)
	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnRows(sqlmock.NewRows([]string{"file_path", "file_hash"}).
			AddRow(existingPath, "matching-hash"))
	mock.ExpectQuery(`SELECT f\.id, f\.owner_id FROM files f`).
		WithArgs("renamed.txt", "user-1").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("SELECT f.name FROM files").
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("original.txt"))
	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("new-file"))
	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	server := newTestFileServer(db, t.TempDir(), nil)
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "renamed.txt", Content: []byte("dup"), UserId: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "content_exists" {
		t.Errorf("expected content_exists, got %s", resp.Status)
	}
}

// === CASE 4: different name + different hash → created ===
func TestUploadFile_Case4_Created(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	expectUploadStart(mock)
	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT f\.id, f\.owner_id FROM files f`).
		WithArgs("brand_new.txt", "user-1").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("new-file"))
	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	server := newTestFileServer(db, t.TempDir(), nil)
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "brand_new.txt", Content: []byte("new"), UserId: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "created" {
		t.Errorf("expected created, got %s", resp.Status)
	}
}

func TestUploadFile_Conflict_BasedOnOutdated_NoConflictClient(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	expectUploadStart(mock)
	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT f\.id, f\.owner_id FROM files f`).
		WithArgs("doc.txt", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "owner_id"}).
			AddRow("file-1", "user-1"))
	mock.ExpectQuery("SELECT version_num, file_hash FROM file_versions").
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"version_num", "file_hash"}).
			AddRow(5, "old-hash"))
	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	server := newTestFileServer(db, t.TempDir(), nil)
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "doc.txt", Content: []byte("e"), UserId: "user-1", BasedOnVersion: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "new_version" {
		t.Errorf("got %s", resp.Status)
	}
}

func TestUploadFile_NoConflict_BasedOnCurrent(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	expectUploadStart(mock)
	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT f\.id, f\.owner_id FROM files f`).
		WithArgs("doc.txt", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "owner_id"}).
			AddRow("file-1", "user-1"))
	mock.ExpectQuery("SELECT version_num, file_hash FROM file_versions").
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"version_num", "file_hash"}).
			AddRow(5, "old-hash"))
	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	server := newTestFileServer(db, t.TempDir(), nil)
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "doc.txt", Content: []byte("u"), UserId: "user-1", BasedOnVersion: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "new_version" {
		t.Errorf("got %s", resp.Status)
	}
}

// === 0.6 — Team membership tests ===

func TestUploadFile_TeamMember_AdminCanUpload(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT role FROM team_members`).
		WithArgs("team-1", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("admin"))

	expectUploadStart(mock)
	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT f\.id, f\.owner_id FROM files f`).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("file-1"))
	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO team_file_links").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	server := newTestFileServer(db, t.TempDir(), nil)
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "team_doc.txt", Content: []byte("c"), UserId: "user-1", TeamId: "team-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "created" {
		t.Errorf("got %s", resp.Status)
	}
}

// 1.1 — duplicate upload to team creates link without new version
func TestUploadFile_DuplicateInTeam_CreatesLink(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// SHA-256 of []byte("c")
	const cHash = "2e7d2c03a9507ae265ecf5b5356885a53393a2029d241394997265a1a25aefc6"

	// User is team editor
	mock.ExpectQuery(`SELECT role FROM team_members`).
		WithArgs("team-1", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("editor"))

	expectUploadStart(mock)
	// Hash exists (deduplicated content)
	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnRows(sqlmock.NewRows([]string{"file_path", "file_hash"}).
			AddRow("/storage/abc", cHash))
	// File with same name exists for this user
	mock.ExpectQuery(`SELECT f\.id, f\.owner_id FROM files f`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "owner_id"}).
			AddRow("file-1", "user-1"))
	// Last version has same hash → CASE 1 duplicate
	mock.ExpectQuery(`SELECT version_num, file_hash FROM file_versions`).
		WillReturnRows(sqlmock.NewRows([]string{"version_num", "file_hash"}).
			AddRow(1, cHash))
	// Link to team is created even though file isn't new
	mock.ExpectExec("INSERT INTO team_file_links").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	server := newTestFileServer(db, t.TempDir(), nil)
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "Core.dll", Content: []byte("c"), UserId: "user-1", TeamId: "team-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "duplicate" {
		t.Errorf("expected status=duplicate, got %s", resp.Status)
	}
}

func TestUploadFile_TeamMember_ViewerCannotUpload(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT role FROM team_members`).
		WithArgs("team-1", "viewer-user").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("viewer"))

	server := newTestFileServer(db, t.TempDir(), nil)
	_, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "x.txt", Content: []byte("c"), UserId: "viewer-user", TeamId: "team-1",
	})
	if err == nil {
		t.Error("expected PermissionDenied for viewer")
	}
}

func TestUploadFile_TeamMember_NonMember(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT role FROM team_members`).
		WithArgs("team-1", "intruder").
		WillReturnError(sql.ErrNoRows)

	server := newTestFileServer(db, t.TempDir(), nil)
	_, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "x.txt", Content: []byte("c"), UserId: "intruder", TeamId: "team-1",
	})
	if err == nil {
		t.Error("expected PermissionDenied for non-member")
	}
}

// === 0.6 — Shared write test ===

func TestUploadFile_SharedFile_UpdatesIfHasWritePermission(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	expectUploadStart(mock)
	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)
	// Bob нашёл файл "doc.txt" принадлежащий Alice (по shared permission)
	mock.ExpectQuery(`SELECT f\.id, f\.owner_id FROM files f`).
		WithArgs("doc.txt", "bob").
		WillReturnRows(sqlmock.NewRows([]string{"id", "owner_id"}).
			AddRow("alice-file", "alice"))
	mock.ExpectQuery("SELECT version_num, file_hash FROM file_versions").
		WithArgs("alice-file").
		WillReturnRows(sqlmock.NewRows([]string{"version_num", "file_hash"}).
			AddRow(1, "alice-hash"))
	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	server := newTestFileServer(db, t.TempDir(), nil)
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "doc.txt", Content: []byte("bob's edit"), UserId: "bob",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "new_version" {
		t.Errorf("expected new_version for shared write, got %s", resp.Status)
	}
	if resp.FileId != "alice-file" {
		t.Errorf("should update alice-file, got %s", resp.FileId)
	}
}

func TestListSharedFiles_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	rows := sqlmock.NewRows([]string{
		"file_id", "filename", "version", "size", "owner_id", "owner_name",
		"can_read", "can_write", "can_delete", "can_share",
	}).AddRow("f1", "s1.txt", 2, 1024, "owner1", "alice", true, false, false, false)
	mock.ExpectQuery("SELECT").
		WithArgs("user-1").
		WillReturnRows(rows)
	server := newTestFileServer(db, "", nil)
	resp, _ := server.ListSharedFiles(context.Background(), &pb.ListSharedFilesRequest{UserId: "user-1"})
	if len(resp.Files) != 1 {
		t.Errorf("expected 1, got %d", len(resp.Files))
	}
}

func TestListSharedFiles_Empty(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectQuery("SELECT").
		WithArgs("loner").
		WillReturnRows(sqlmock.NewRows([]string{
			"file_id", "filename", "version", "size", "owner_id", "owner_name",
			"can_read", "can_write", "can_delete", "can_share",
		}))
	server := newTestFileServer(db, "", nil)
	resp, _ := server.ListSharedFiles(context.Background(), &pb.ListSharedFilesRequest{UserId: "loner"})
	if len(resp.Files) != 0 {
		t.Errorf("expected 0, got %d", len(resp.Files))
	}
}

// === 1.1 — Team Files tests ===

func TestListFiles_Personal_ExcludesTeamFiles(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Personal query (team_id IS NULL)
	mock.ExpectQuery(`f\.owner_id = \$1 AND f\.is_deleted`).
		WithArgs("user-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "version_num", "size_bytes", "owner_id"}).
			AddRow("p1", "personal.txt", 1, 100, "user-1"))

	server := newTestFileServer(db, "", nil)
	resp, err := server.ListFiles(context.Background(), &pb.ListFilesRequest{
		UserId: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Files) != 1 {
		t.Errorf("expected 1 personal file, got %d", len(resp.Files))
	}
}

func TestListFiles_TeamFiles_MemberCanList(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT role FROM team_members`).
		WithArgs("team-1", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("editor"))

	mock.ExpectQuery(`JOIN team_file_links tfl`).
		WithArgs("team-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "version_num", "size_bytes", "owner_id"}).
			AddRow("tf1", "team_doc.txt", 1, 200, "alice").
			AddRow("tf2", "report.pdf", 2, 500, "bob"))

	server := newTestFileServer(db, "", nil)
	resp, err := server.ListFiles(context.Background(), &pb.ListFilesRequest{
		UserId: "user-1",
		TeamId: "team-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Files) != 2 {
		t.Errorf("expected 2 team files, got %d", len(resp.Files))
	}
}

func TestListFiles_TeamFiles_NonMemberDenied(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT role FROM team_members`).
		WithArgs("team-1", "intruder").
		WillReturnError(sql.ErrNoRows)

	server := newTestFileServer(db, "", nil)
	_, err := server.ListFiles(context.Background(), &pb.ListFilesRequest{
		UserId: "intruder",
		TeamId: "team-1",
	})
	if err == nil {
		t.Error("expected PermissionDenied for non-member")
	}
}

// === Team file access tests (checkFileAccess via GetFile) ===

func TestGetFile_TeamMember_CanRead(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "team_doc.txt")
	os.WriteFile(filePath, []byte("team content"), 0644)

	// checkFileAccess: file has team_id, user is not owner
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files`).
		WithArgs("file-uuid").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).
			AddRow("owner-id", false))

		// Team file_link check — JOIN with team_members
	mock.ExpectQuery(`FROM team_file_links tfl`).
		WithArgs("file-uuid", "viewer-user").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("viewer"))

	// Main GetFile query
	mock.ExpectQuery("SELECT f.name, fv.file_path, fv.file_hash, fv.version_num").
		WillReturnRows(sqlmock.NewRows([]string{"name", "file_path", "file_hash", "version_num"}).
			AddRow("team_doc.txt", filePath, "1d97e9456620d9f7b5c636f4933f987e843c1d88ce075e6e78f5f07a14b21087", 1))

	server := newTestFileServer(db, tmpDir, authz.NewChecker(db))
	_, err := server.GetFile(context.Background(), &pb.GetFileRequest{
		FileId: "file-uuid", UserId: "viewer-user",
	})
	if err != nil {
		t.Fatal("team viewer should be able to read team file, got error:", err)
	}
}

func TestGetFile_NonMember_Denied(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files`).
		WithArgs("file-uuid").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).
			AddRow("owner-id", false))

		// File is not linked to any team where this user is a member
	mock.ExpectQuery(`FROM team_file_links tfl`).
		WithArgs("file-uuid", "intruder").
		WillReturnError(sql.ErrNoRows)

	// Fall through to personal permissions check — also no row
	mock.ExpectQuery(`SELECT can_read, can_write FROM permissions`).
		WithArgs("file-uuid", "intruder").
		WillReturnError(sql.ErrNoRows)

	server := newTestFileServer(db, "", nil)
	_, err := server.GetFile(context.Background(), &pb.GetFileRequest{
		FileId: "file-uuid", UserId: "intruder",
	})
	if err == nil {
		t.Error("expected PermissionDenied for non-member")
	}
}

func TestGetFile_PersonalFile_NonOwner_Denied(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Personal file (no team), not owner
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files`).
		WithArgs("file-uuid").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).
			AddRow("alice", false))

	// No permissions for this user
	mock.ExpectQuery(`SELECT can_read, can_write FROM permissions`).
		WithArgs("file-uuid", "bob").
		WillReturnError(sql.ErrNoRows)

	server := newTestFileServer(db, "", nil)
	_, err := server.GetFile(context.Background(), &pb.GetFileRequest{
		FileId: "file-uuid", UserId: "bob",
	})
	if err == nil {
		t.Error("expected PermissionDenied for non-owner accessing personal file")
	}
}

func TestUploadFile_WithFileId_NotFound(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT owner_id, is_deleted FROM files WHERE id").
		WithArgs("missing").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).
			AddRow("alice", false))
	mock.ExpectQuery("FROM team_file_links tfl").
		WithArgs("missing", "bob").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("SELECT can_read, can_write FROM permissions").
		WithArgs("missing", "bob").
		WillReturnError(sql.ErrNoRows)

	server := newTestFileServer(db, t.TempDir(), authz.NewChecker(db))
	_, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		FileId: "missing", Filename: "doc.txt", Content: []byte("x"), UserId: "bob",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

