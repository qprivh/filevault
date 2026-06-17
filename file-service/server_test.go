package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	pb "filevault/proto/file"

	"github.com/DATA-DOG/go-sqlmock"
)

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

	server := &fileServer{db: db, storageRoot: t.TempDir()}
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

	server := &fileServer{db: db, storageRoot: t.TempDir()}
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
	mock.ExpectQuery("SELECT f.name, fv.file_path, fv.version_num").
		WillReturnRows(sqlmock.NewRows([]string{"name", "file_path", "version_num"}).
			AddRow("stored.txt", filePath, 1))
	server := &fileServer{db: db, storageRoot: tmpDir}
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
	mock.ExpectQuery("SELECT f.name, fv.file_path, fv.version_num").
		WillReturnError(sql.ErrNoRows)
	server := &fileServer{db: db, storageRoot: t.TempDir()}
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
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE files SET is_deleted").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	server := &fileServer{db: db, storageRoot: t.TempDir()}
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
	server := &fileServer{db: db, storageRoot: t.TempDir()}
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
	server := &fileServer{db: db, storageRoot: t.TempDir()}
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
	server := &fileServer{db: db, storageRoot: t.TempDir()}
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

	server := &fileServer{db: db, storageRoot: t.TempDir()}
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

	server := &fileServer{db: db, storageRoot: t.TempDir()}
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

	server := &fileServer{db: db, storageRoot: t.TempDir()}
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

	server := &fileServer{db: db, storageRoot: t.TempDir()}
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

	server := &fileServer{db: db, storageRoot: t.TempDir(), conflict: nil}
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

	server := &fileServer{db: db, storageRoot: t.TempDir()}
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
	mock.ExpectCommit()

	server := &fileServer{db: db, storageRoot: t.TempDir()}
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

func TestUploadFile_TeamMember_ViewerCannotUpload(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT role FROM team_members`).
		WithArgs("team-1", "viewer-user").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("viewer"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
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

	server := &fileServer{db: db, storageRoot: t.TempDir()}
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

	server := &fileServer{db: db, storageRoot: t.TempDir()}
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
	server := &fileServer{db: db}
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
	server := &fileServer{db: db}
	resp, _ := server.ListSharedFiles(context.Background(), &pb.ListSharedFilesRequest{UserId: "loner"})
	if len(resp.Files) != 0 {
		t.Errorf("expected 0, got %d", len(resp.Files))
	}
}
