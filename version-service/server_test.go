package main

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"filevault/internal/audit"
	"filevault/internal/authz"
	pb "filevault/proto/version"

	"github.com/DATA-DOG/go-sqlmock"
)

func newVersionTestServer(db *sql.DB) *versionServer {
	return &versionServer{store: newVersionStore(db), audit: audit.NewClient()}
}

// newVersionTestServerWithAuthz также включает authz — тест должен мокать его запросы.
func newVersionTestServerWithAuthz(db *sql.DB) *versionServer {
	return &versionServer{store: newVersionStore(db), audit: audit.NewClient(), authz: authz.NewChecker(db)}
}

// Helper — мокирует успешную проверку доступа (user является owner-ом)
func expectAccessGrantedAsOwner(mock sqlmock.Sqlmock, fileID, userID string) {
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs(fileID).
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).
			AddRow(userID, false))
}

func TestGetHistory_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	expectAccessGrantedAsOwner(mock, "file-1", "user-1")

	rows := sqlmock.NewRows([]string{
		"id", "version_num", "uploaded_by", "uploader_email", "comment", "size_bytes", "created_at",
	}).
		AddRow("v1", 1, "user-1", "", "initial", int64(1024), time.Now()).
		AddRow("v2", 2, "user-1", "", "update", int64(2048), time.Now())

	mock.ExpectQuery(`SELECT fv.id, fv.version_num`).
		WithArgs("file-1").
		WillReturnRows(rows)

	server := newVersionTestServerWithAuthz(db)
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

	expectAccessGrantedAsOwner(mock, "nonexistent", "user-1")

	mock.ExpectQuery(`SELECT fv.id, fv.version_num`).
		WithArgs("nonexistent").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "version_num", "uploaded_by", "uploader_email", "comment", "size_bytes", "created_at",
		}))

	server := newVersionTestServerWithAuthz(db)
	resp, err := server.GetHistory(context.Background(), &pb.GetHistoryRequest{
		FileId: "nonexistent",
		UserId: "user-1",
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

	expectAccessGrantedAsOwner(mock, "file-1", "user-1")
	mock.ExpectQuery(`SELECT fv.id, fv.version_num`).WillReturnError(sql.ErrConnDone)

	server := newVersionTestServerWithAuthz(db)
	_, err := server.GetHistory(context.Background(), &pb.GetHistoryRequest{
		FileId: "file-1",
		UserId: "user-1",
	})
	if err == nil {
		t.Error("expected db error")
	}
}

func TestGetHistory_OrderedByVersion(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	expectAccessGrantedAsOwner(mock, "file-1", "u1")

	rows := sqlmock.NewRows([]string{
		"id", "version_num", "uploaded_by", "uploader_email", "comment", "size_bytes", "created_at",
	}).
		AddRow("v1", 1, "u1", "", "first", int64(100), time.Now()).
		AddRow("v2", 2, "u1", "", "second", int64(200), time.Now()).
		AddRow("v3", 3, "u1", "", "third", int64(300), time.Now())

	mock.ExpectQuery(`SELECT fv.id, fv.version_num`).
		WithArgs("file-1").
		WillReturnRows(rows)

	server := newVersionTestServerWithAuthz(db)
	resp, err := server.GetHistory(context.Background(), &pb.GetHistoryRequest{
		FileId: "file-1",
		UserId: "u1",
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range resp.Versions {
		if v.VersionNum != int32(i+1) {
			t.Errorf("version %d: expected num %d, got %d", i, i+1, v.VersionNum)
		}
	}
}

// 0.3 — Authorization tests

func TestGetHistory_FileNotFound(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("missing").
		WillReturnError(sql.ErrNoRows)

	server := newVersionTestServerWithAuthz(db)
	_, err := server.GetHistory(context.Background(), &pb.GetHistoryRequest{
		FileId: "missing",
		UserId: "user-1",
	})
	if err == nil {
		t.Error("expected NotFound error")
	}
}

func TestGetHistory_AccessDenied_NoPermission(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Owner — другой юзер
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).
			AddRow("other-user", false))

	// Permissions нет
	mock.ExpectQuery(`SELECT can_read, can_write FROM permissions`).
		WithArgs("intruder", "file-1").
		WillReturnError(sql.ErrNoRows)

	server := newVersionTestServerWithAuthz(db)
	_, err := server.GetHistory(context.Background(), &pb.GetHistoryRequest{
		FileId: "file-1",
		UserId: "intruder",
	})
	if err == nil {
		t.Error("expected PermissionDenied")
	}
}

func TestGetHistory_AccessGranted_ViaPermission(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).
			AddRow("alice", false))

	// No team linkage — fall through to permissions
	mock.ExpectQuery(`FROM team_file_links tfl`).
		WithArgs("file-1", "bob").
		WillReturnError(sql.ErrNoRows)

	mock.ExpectQuery(`SELECT can_read, can_write FROM permissions`).
		WithArgs("file-1", "bob").
		WillReturnRows(sqlmock.NewRows([]string{"can_read", "can_write"}).
			AddRow(true, false))

	mock.ExpectQuery(`SELECT fv.id, fv.version_num`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "version_num", "uploaded_by", "uploader_email", "comment", "size_bytes", "created_at",
		}).AddRow("v1", 1, "alice", "", "init", int64(100), time.Now()))

	server := newVersionTestServerWithAuthz(db)
	resp, err := server.GetHistory(context.Background(), &pb.GetHistoryRequest{
		FileId: "file-1",
		UserId: "bob",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Versions) != 1 {
		t.Errorf("expected 1 version, got %d", len(resp.Versions))
	}
}

func TestRevertToVersion_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	expectAccessGrantedAsOwner(mock, "file-1", "user-1")

	mock.ExpectBegin()

	mock.ExpectQuery(`SELECT file_path, file_hash, size_bytes FROM file_versions`).
		WithArgs("file-1", int32(1)).
		WillReturnRows(sqlmock.NewRows([]string{"file_path", "file_hash", "size_bytes"}).
			AddRow("/storage/ab/abcd1234.txt", "abcd1234", 1024))

	mock.ExpectQuery(`SELECT COALESCE`).
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(int32(2)))

	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectExec("INSERT INTO audit_outbox").
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectCommit()

	server := newVersionTestServerWithAuthz(db)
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

	expectAccessGrantedAsOwner(mock, "file-1", "user-1")

	mock.ExpectQuery(`SELECT file_path, file_hash, size_bytes FROM file_versions`).
		WithArgs("file-1", int32(99)).
		WillReturnError(sql.ErrNoRows)

	server := newVersionTestServerWithAuthz(db)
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

	expectAccessGrantedAsOwner(mock, "file-1", "user-1")
	mock.ExpectQuery(`SELECT file_path, file_hash, size_bytes FROM file_versions`).
		WillReturnError(sql.ErrConnDone)

	server := newVersionTestServerWithAuthz(db)
	_, err := server.RevertToVersion(context.Background(), &pb.RevertRequest{
		FileId:     "file-1",
		VersionNum: 1,
		UserId:     "user-1",
	})
	if err == nil {
		t.Error("expected db error")
	}
}

func TestRevertToVersion_InsertFails(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	expectAccessGrantedAsOwner(mock, "file-1", "user-1")

	mock.ExpectQuery(`SELECT file_path, file_hash, size_bytes FROM file_versions`).
		WithArgs("file-1", int32(1)).
		WillReturnRows(sqlmock.NewRows([]string{"file_path", "file_hash", "size_bytes"}).
			AddRow("/storage/x.txt", "hash", 100))

	mock.ExpectQuery(`SELECT COALESCE`).
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(2))

	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnError(sql.ErrConnDone)

	server := newVersionTestServerWithAuthz(db)
	_, err := server.RevertToVersion(context.Background(), &pb.RevertRequest{
		FileId:     "file-1",
		VersionNum: 1,
		UserId:     "user-1",
	})
	if err == nil {
		t.Error("expected error on insert failure")
	}
}

// 0.3 — Revert requires WRITE permission
func TestRevertToVersion_AccessDenied_ReadOnly(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).
			AddRow("alice", false))

	// Bob имеет только read, не может revert
	mock.ExpectQuery(`SELECT can_read, can_write FROM permissions`).
		WithArgs("file-1", "bob").
		WillReturnRows(sqlmock.NewRows([]string{"can_read", "can_write"}).
			AddRow(true, false))

	server := newVersionTestServerWithAuthz(db)
	_, err := server.RevertToVersion(context.Background(), &pb.RevertRequest{
		FileId:     "file-1",
		VersionNum: 1,
		UserId:     "bob",
	})
	if err == nil {
		t.Error("expected PermissionDenied for read-only user")
	}
}


func TestGetHistory_TeamViewer_CanRead(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).
			AddRow("owner-id", false))

	mock.ExpectQuery(`FROM team_file_links tfl`).WithArgs("file-1", "viewer-user").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("viewer"))

	mock.ExpectQuery(`SELECT fv.id, fv.version_num`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "version_num", "uploaded_by", "uploader_email", "comment", "size_bytes", "created_at"}).
			AddRow("v1", 1, "owner-id", "", "initial", int64(100), time.Now()))

	server := newVersionTestServerWithAuthz(db)
	resp, err := server.GetHistory(context.Background(), &pb.GetHistoryRequest{
		FileId: "file-1", UserId: "viewer-user",
	})
	if err != nil {
		t.Fatal("team viewer should be able to read history, got:", err)
	}
	if len(resp.Versions) != 1 {
		t.Errorf("expected 1 version, got %d", len(resp.Versions))
	}
}

func TestRevertToVersion_TeamViewer_Denied(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).
			AddRow("owner-id", false))

	// User is a team viewer — can NOT write
	mock.ExpectQuery(`FROM team_file_links tfl`).WithArgs("file-1", "viewer-user").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("viewer"))

	server := newVersionTestServerWithAuthz(db)
	_, err := server.RevertToVersion(context.Background(), &pb.RevertRequest{
		FileId: "file-1", VersionNum: 1, UserId: "viewer-user",
	})
	if err == nil {
		t.Error("team viewer should NOT be able to revert (write)")
	}
}
