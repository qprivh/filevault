package main

import (
	"context"
	"database/sql"
	"testing"
	"time"

	pb "filevault/proto/version"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestGetHistory_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	rows := sqlmock.NewRows([]string{
		"id", "version_num", "uploaded_by", "comment", "size_bytes", "created_at",
	}).
		AddRow("v-uuid-1", 1, "user-1", "initial upload", 1024, time.Now()).
		AddRow("v-uuid-2", 2, "user-1", "updated content", 2048, time.Now())

	mock.ExpectQuery("SELECT").
		WithArgs("file-uuid-1").
		WillReturnRows(rows)

	server := &versionServer{db: db}
	resp, err := server.GetHistory(context.Background(), &pb.GetHistoryRequest{
		FileId: "file-uuid-1",
		UserId: "user-1",
	})

	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
	if len(resp.Versions) != 2 {
		t.Errorf("expected 2 versions, got: %d", len(resp.Versions))
	}
	if resp.Versions[0].VersionNum != 1 {
		t.Errorf("expected version 1, got: %d", resp.Versions[0].VersionNum)
	}
}

func TestGetHistory_NoVersions(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT").
		WithArgs("nonexistent-file").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "version_num", "uploaded_by", "comment", "size_bytes", "created_at",
		}))

	server := &versionServer{db: db}
	resp, err := server.GetHistory(context.Background(), &pb.GetHistoryRequest{
		FileId: "nonexistent-file",
	})

	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
	if len(resp.Versions) != 0 {
		t.Errorf("expected 0 versions, got: %d", len(resp.Versions))
	}
}

func TestRevertToVersion_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT file_path, file_hash, size_bytes FROM file_versions").
		WithArgs("file-uuid-1", 1).
		WillReturnRows(sqlmock.NewRows([]string{"file_path", "file_hash", "size_bytes"}).
			AddRow("/storage/ab/abcd1234.txt", "abcd1234", 1024))

	mock.ExpectQuery("SELECT COALESCE").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(2))

	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnResult(sqlmock.NewResult(1, 1))

	server := &versionServer{db: db}
	resp, err := server.RevertToVersion(context.Background(), &pb.RevertRequest{
		FileId:     "file-uuid-1",
		VersionNum: 1,
		UserId:     "user-1",
	})

	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
	if resp.NewVersion != 3 {
		t.Errorf("expected new version 3, got: %d", resp.NewVersion)
	}
}

func TestRevertToVersion_NotFound(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT file_path, file_hash, size_bytes FROM file_versions").
		WithArgs("file-uuid-1", 99).
		WillReturnError(sql.ErrNoRows)

	server := &versionServer{db: db}
	_, err := server.RevertToVersion(context.Background(), &pb.RevertRequest{
		FileId:     "file-uuid-1",
		VersionNum: 99,
		UserId:     "user-1",
	})

	if err == nil {
		t.Error("expected error for non-existent version")
	}
}
