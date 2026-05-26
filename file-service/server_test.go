package main

import (
	"context"
	"database/sql"
	"testing"

	pb "filevault/proto/file"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestUploadFile_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery("SELECT file_path FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)

	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("file-uuid-1234"))

	mock.ExpectQuery("SELECT COALESCE").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(0))

	mock.ExpectQuery("INSERT INTO file_versions").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("version-uuid-1"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "test.txt",
		Content:  []byte("hello world"),
		UserId:   "user-uuid-1",
	})

	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
	if resp.FileHash == "" {
		t.Error("expected file hash")
	}
}

func TestUploadFile_Deduplication(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	existingPath := t.TempDir() + "/existing.txt"

	mock.ExpectQuery("SELECT file_path FROM file_versions WHERE file_hash").
		WillReturnRows(sqlmock.NewRows([]string{"file_path"}).AddRow(existingPath))

	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("file-uuid-5678"))

	mock.ExpectQuery("SELECT COALESCE").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(0))

	mock.ExpectQuery("INSERT INTO file_versions").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("version-uuid-2"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "duplicate.txt",
		Content:  []byte("hello world"),
		UserId:   "user-uuid-1",
	})

	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
	if resp.FileId == "" {
		t.Error("expected file id")
	}
}
