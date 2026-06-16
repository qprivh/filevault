package main

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	pb "filevault/proto/version"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestGetHistory_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("file-1", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	rows := sqlmock.NewRows([]string{
		"id", "version_num", "uploaded_by", "comment", "size_bytes", "created_at",
	}).
		AddRow("v1", 1, "user-1", "initial", 1024, time.Now()).
		AddRow("v2", 2, "user-1", "update", 2048, time.Now())

	mock.ExpectQuery("SELECT").
		WithArgs("file-1").
		WillReturnRows(rows)

	server := &versionServer{db: db}
	resp, err := server.GetHistory(context.Background(), &pb.GetHistoryRequest{
		FileId: "file-1",
		UserId: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Versions) != 2 {
		t.Errorf("expected 2 versions, got %d", len(resp.Versions))
	}
}

func TestGetHistory_NoVersions(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("nonexistent", "").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	mock.ExpectQuery("SELECT").
		WithArgs("nonexistent").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "version_num", "uploaded_by", "comment", "size_bytes", "created_at",
		}))

	server := &versionServer{db: db}
	resp, err := server.GetHistory(context.Background(), &pb.GetHistoryRequest{
		FileId: "nonexistent",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Versions) != 0 {
		t.Errorf("expected 0 versions, got %d", len(resp.Versions))
	}
}

func TestGetHistory_DBError(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT").WillReturnError(sql.ErrConnDone)

	server := &versionServer{db: db}
	_, err := server.GetHistory(context.Background(), &pb.GetHistoryRequest{
		FileId: "file-1",
	})
	if err == nil {
		t.Error("expected db error")
	}
}

func TestGetHistory_OrderedByVersion(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("file-1", "").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	rows := sqlmock.NewRows([]string{
		"id", "version_num", "uploaded_by", "comment", "size_bytes", "created_at",
	}).
		AddRow("v1", 1, "u1", "first", 100, time.Now()).
		AddRow("v2", 2, "u1", "second", 200, time.Now()).
		AddRow("v3", 3, "u1", "third", 300, time.Now())

	mock.ExpectQuery("SELECT").
		WithArgs("file-1").
		WillReturnRows(rows)

	server := &versionServer{db: db}
	resp, _ := server.GetHistory(context.Background(), &pb.GetHistoryRequest{FileId: "file-1"})

	for i, v := range resp.Versions {
		if v.VersionNum != int32(i+1) {
			t.Errorf("version %d: expected num %d, got %d", i, i+1, v.VersionNum)
		}
	}
}

func TestRevertToVersion_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("file-1", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	mock.ExpectQuery("SELECT file_path, file_hash, size_bytes FROM file_versions").
		WithArgs("file-1", int32(1)).
		WillReturnRows(sqlmock.NewRows([]string{"file_path", "file_hash", "size_bytes"}).
			AddRow("/storage/ab/abcd1234.txt", "abcd1234", 1024))

	mock.ExpectQuery("SELECT COALESCE").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(2))

	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnResult(sqlmock.NewResult(1, 1))

	server := &versionServer{db: db}
	resp, err := server.RevertToVersion(context.Background(), &pb.RevertRequest{
		FileId:     "file-1",
		VersionNum: 1,
		UserId:     "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.NewVersion != 3 {
		t.Errorf("expected new version 3, got %d", resp.NewVersion)
	}
	if !resp.Success {
		t.Error("expected success")
	}
}

func TestRevertToVersion_NotFound(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("file-1", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	mock.ExpectQuery("SELECT file_path, file_hash, size_bytes FROM file_versions").
		WithArgs("file-1", int32(99)).
		WillReturnError(sql.ErrNoRows)

	server := &versionServer{db: db}
	_, err := server.RevertToVersion(context.Background(), &pb.RevertRequest{
		FileId:     "file-1",
		VersionNum: 99,
		UserId:     "user-1",
	})
	if err == nil {
		t.Error("expected error for non-existent version")
	}
}

func TestRevertToVersion_DBError(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("file-1", "").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	mock.ExpectQuery("SELECT file_path, file_hash, size_bytes FROM file_versions").
		WillReturnError(sql.ErrConnDone)

	server := &versionServer{db: db}
	_, err := server.RevertToVersion(context.Background(), &pb.RevertRequest{
		FileId:     "file-1",
		VersionNum: 1,
	})
	if err == nil {
		t.Error("expected db error")
	}
}

func TestRevertToVersion_InsertFails(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WithArgs("file-1", "").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	mock.ExpectQuery("SELECT file_path, file_hash, size_bytes FROM file_versions").
		WithArgs("file-1", int32(1)).
		WillReturnRows(sqlmock.NewRows([]string{"file_path", "file_hash", "size_bytes"}).
			AddRow("/storage/x.txt", "hash", 100))

	mock.ExpectQuery("SELECT COALESCE").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(2))

	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnError(sql.ErrConnDone)

	server := &versionServer{db: db}
	_, err := server.RevertToVersion(context.Background(), &pb.RevertRequest{
		FileId:     "file-1",
		VersionNum: 1,
	})
	if err == nil {
		t.Error("expected error on insert failure")
	}
}

func TestCompareVersions_DifferentContent(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT version_num, file_hash, size_bytes").
		WithArgs("file-1", int32(1), int32(2)).
		WillReturnRows(sqlmock.NewRows([]string{
			"version_num", "file_hash", "size_bytes", "comment", "created_at",
		}).
			AddRow(1, "hashA", 100, "first", time.Now()).
			AddRow(2, "hashB", 250, "second", time.Now()))

	server := &versionServer{db: db}
	resp, err := server.CompareVersions(context.Background(), &pb.CompareRequest{
		FileId:   "file-1",
		VersionA: 1,
		VersionB: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.Diff, "DIFFERENT") {
		t.Errorf("expected diff to report different content, got: %s", resp.Diff)
	}
	if !strings.Contains(resp.Diff, "+150") {
		t.Errorf("expected size delta +150, got: %s", resp.Diff)
	}
}

func TestCompareVersions_SameVersion(t *testing.T) {
	server := &versionServer{}
	resp, err := server.CompareVersions(context.Background(), &pb.CompareRequest{
		FileId:   "file-1",
		VersionA: 3,
		VersionB: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.Diff, "identical") {
		t.Errorf("expected identical message, got: %s", resp.Diff)
	}
}

func TestCompareVersions_VersionMissing(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT version_num, file_hash, size_bytes").
		WithArgs("file-1", int32(1), int32(9)).
		WillReturnRows(sqlmock.NewRows([]string{
			"version_num", "file_hash", "size_bytes", "comment", "created_at",
		}).
			AddRow(1, "hashA", 100, "first", time.Now()))

	server := &versionServer{db: db}
	_, err := server.CompareVersions(context.Background(), &pb.CompareRequest{
		FileId:   "file-1",
		VersionA: 1,
		VersionB: 9,
	})
	if err == nil {
		t.Error("expected NotFound when a version is missing")
	}
}
