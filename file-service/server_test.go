package main

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	pb "filevault/proto/file"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestUploadFile_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT file_path FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("file-uuid"))
	mock.ExpectQuery("SELECT COALESCE").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(0))
	mock.ExpectQuery("INSERT INTO file_versions").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("version-uuid"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "test.txt",
		Content:  []byte("hello world"),
		UserId:   "user-uuid",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.FileHash == "" {
		t.Error("expected file hash")
	}
	if resp.Version != 1 {
		t.Errorf("expected version 1, got %d", resp.Version)
	}
}

func TestUploadFile_Deduplication(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	existingPath := filepath.Join(t.TempDir(), "existing.txt")
	os.WriteFile(existingPath, []byte("hello world"), 0644)

	mock.ExpectQuery("SELECT file_path FROM file_versions WHERE file_hash").
		WillReturnRows(sqlmock.NewRows([]string{"file_path"}).AddRow(existingPath))
	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("file-uuid-2"))
	mock.ExpectQuery("SELECT COALESCE").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(0))
	mock.ExpectQuery("INSERT INTO file_versions").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("version-uuid-2"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "duplicate.txt",
		Content:  []byte("hello world"),
		UserId:   "user-uuid",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.FileId == "" {
		t.Error("expected file id")
	}
}

func TestUploadFile_EmptyContent(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT file_path FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("empty-file"))
	mock.ExpectQuery("SELECT COALESCE").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(0))
	mock.ExpectQuery("INSERT INTO file_versions").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("empty-version"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "empty.txt",
		Content:  []byte{},
		UserId:   "user-uuid",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.FileHash == "" {
		t.Error("empty file should still have hash")
	}
}

func TestUploadFile_NewVersion(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT file_path FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("existing-file"))
	mock.ExpectQuery("SELECT COALESCE").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(3))
	mock.ExpectQuery("INSERT INTO file_versions").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("v4"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "update.txt",
		Content:  []byte("new content"),
		UserId:   "user-uuid",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Version != 4 {
		t.Errorf("expected version 4, got %d", resp.Version)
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
		FileId: "file-uuid",
		UserId: "user-uuid",
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Content) != "file content here" {
		t.Errorf("wrong content: %s", string(resp.Content))
	}
	if resp.Filename != "stored.txt" {
		t.Errorf("wrong filename: %s", resp.Filename)
	}
}

func TestGetFile_NotFound(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT f.name, fv.file_path, fv.version_num").
		WillReturnError(sql.ErrNoRows)

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	_, err := server.GetFile(context.Background(), &pb.GetFileRequest{
		FileId: "nonexistent",
		UserId: "user-uuid",
	})
	if err == nil {
		t.Error("expected not found error")
	}
}

func TestDeleteFile_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectExec("UPDATE files SET is_deleted").
		WillReturnResult(sqlmock.NewResult(0, 1))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.DeleteFile(context.Background(), &pb.DeleteFileRequest{
		FileId: "file-uuid",
		UserId: "owner-uuid",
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

	mock.ExpectExec("UPDATE files SET is_deleted").
		WillReturnResult(sqlmock.NewResult(0, 0))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	_, err := server.DeleteFile(context.Background(), &pb.DeleteFileRequest{
		FileId: "file-uuid",
		UserId: "not-owner",
	})
	if err == nil {
		t.Error("expected error when not owner")
	}
}

func TestListFiles_Empty(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT f.id, f.name, fv.version_num").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "version_num", "size_bytes", "owner_id",
		}))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.ListFiles(context.Background(), &pb.ListFilesRequest{
		UserId: "user-uuid",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Files) != 0 {
		t.Errorf("expected empty list, got %d", len(resp.Files))
	}
}

func TestListFiles_WithFiles(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT f.id, f.name, fv.version_num").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "version_num", "size_bytes", "owner_id",
		}).
			AddRow("f1", "doc.pdf", 1, 1024, "user-uuid").
			AddRow("f2", "image.png", 2, 2048, "user-uuid"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.ListFiles(context.Background(), &pb.ListFilesRequest{
		UserId: "user-uuid",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Files) != 2 {
		t.Errorf("expected 2 files, got %d", len(resp.Files))
	}
}
