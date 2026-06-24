package authz

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func newMock(t *testing.T) (*Checker, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return NewChecker(db), mock
}

func TestCheckFileAccess_Owner_Read(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("user-1", false))

	err := c.CheckFileAccess(context.Background(), "file-1", "user-1", false)
	if err != nil {
		t.Fatal("owner should have read access:", err)
	}
}

func TestCheckFileAccess_Owner_Write(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("user-1", false))

	err := c.CheckFileAccess(context.Background(), "file-1", "user-1", true)
	if err != nil {
		t.Fatal("owner should have write access:", err)
	}
}

func TestCheckFileAccess_NotFound(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("missing").
		WillReturnError(sql.ErrNoRows)

	err := c.CheckFileAccess(context.Background(), "missing", "user-1", false)
	if err == nil {
		t.Fatal("expected error")
	}
	if status.Code(err) != codes.NotFound {
		t.Errorf("expected NotFound, got %v", status.Code(err))
	}
}

func TestCheckFileAccess_Deleted(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("owner", true))

	err := c.CheckFileAccess(context.Background(), "file-1", "user-1", false)
	if err == nil {
		t.Fatal("expected error")
	}
	if status.Code(err) != codes.NotFound {
		t.Errorf("expected NotFound, got %v", status.Code(err))
	}
}

func TestCheckFileAccess_DBError_OnFileCheck(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnError(sql.ErrConnDone)

	err := c.CheckFileAccess(context.Background(), "file-1", "user-1", false)
	if status.Code(err) != codes.Internal {
		t.Errorf("expected Internal, got %v", status.Code(err))
	}
}

func TestCheckFileAccess_TeamAdmin_Write(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("alice", false))
	mock.ExpectQuery(`FROM team_file_links tfl`).
		WithArgs("file-1", "bob").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("admin"))

	err := c.CheckFileAccess(context.Background(), "file-1", "bob", true)
	if err != nil {
		t.Fatal("team admin should have write access:", err)
	}
}

func TestCheckFileAccess_TeamEditor_Write(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("alice", false))
	mock.ExpectQuery(`FROM team_file_links tfl`).
		WithArgs("file-1", "bob").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("editor"))

	err := c.CheckFileAccess(context.Background(), "file-1", "bob", true)
	if err != nil {
		t.Fatal("team editor should have write access:", err)
	}
}

func TestCheckFileAccess_TeamEditor_Read(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("alice", false))
	mock.ExpectQuery(`FROM team_file_links tfl`).
		WithArgs("file-1", "bob").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("editor"))

	err := c.CheckFileAccess(context.Background(), "file-1", "bob", false)
	if err != nil {
		t.Fatal("team editor should have read access:", err)
	}
}

func TestCheckFileAccess_TeamViewer_Read(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("alice", false))
	mock.ExpectQuery(`FROM team_file_links tfl`).
		WithArgs("file-1", "bob").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("viewer"))

	err := c.CheckFileAccess(context.Background(), "file-1", "bob", false)
	if err != nil {
		t.Fatal("team viewer should have read access:", err)
	}
}

func TestCheckFileAccess_TeamViewer_Write_Denied(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("alice", false))
	mock.ExpectQuery(`FROM team_file_links tfl`).
		WithArgs("file-1", "bob").
		WillReturnRows(sqlmock.NewRows([]string{"role"}).AddRow("viewer"))

	err := c.CheckFileAccess(context.Background(), "file-1", "bob", true)
	if err == nil {
		t.Fatal("expected error")
	}
	if status.Code(err) != codes.PermissionDenied {
		t.Errorf("expected PermissionDenied, got %v", status.Code(err))
	}
}

func TestCheckFileAccess_TeamLink_DBError(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("alice", false))
	mock.ExpectQuery(`FROM team_file_links tfl`).
		WithArgs("file-1", "bob").
		WillReturnError(sql.ErrConnDone)

	err := c.CheckFileAccess(context.Background(), "file-1", "bob", false)
	if status.Code(err) != codes.Internal {
		t.Errorf("expected Internal, got %v", status.Code(err))
	}
}

func TestCheckFileAccess_Permission_ReadGranted(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("alice", false))
	mock.ExpectQuery(`FROM team_file_links tfl`).
		WithArgs("file-1", "bob").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT can_read, can_write FROM permissions`).
		WithArgs("file-1", "bob").
		WillReturnRows(sqlmock.NewRows([]string{"can_read", "can_write"}).AddRow(true, false))

	err := c.CheckFileAccess(context.Background(), "file-1", "bob", false)
	if err != nil {
		t.Fatal("user with can_read should have read access:", err)
	}
}

func TestCheckFileAccess_Permission_WriteDenied(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("alice", false))
	mock.ExpectQuery(`FROM team_file_links tfl`).
		WithArgs("file-1", "bob").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT can_read, can_write FROM permissions`).
		WithArgs("file-1", "bob").
		WillReturnRows(sqlmock.NewRows([]string{"can_read", "can_write"}).AddRow(true, false))

	err := c.CheckFileAccess(context.Background(), "file-1", "bob", true)
	if err == nil {
		t.Fatal("expected error")
	}
	if status.Code(err) != codes.PermissionDenied {
		t.Errorf("expected PermissionDenied, got %v", status.Code(err))
	}
}

func TestCheckFileAccess_Permission_WriteGranted(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("alice", false))
	mock.ExpectQuery(`FROM team_file_links tfl`).
		WithArgs("file-1", "bob").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT can_read, can_write FROM permissions`).
		WithArgs("file-1", "bob").
		WillReturnRows(sqlmock.NewRows([]string{"can_read", "can_write"}).AddRow(true, true))

	err := c.CheckFileAccess(context.Background(), "file-1", "bob", true)
	if err != nil {
		t.Fatal("user with can_write should have write access:", err)
	}
}

func TestCheckFileAccess_NoPermissions(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("alice", false))
	mock.ExpectQuery(`FROM team_file_links tfl`).
		WithArgs("file-1", "bob").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT can_read, can_write FROM permissions`).
		WithArgs("file-1", "bob").
		WillReturnError(sql.ErrNoRows)

	err := c.CheckFileAccess(context.Background(), "file-1", "bob", false)
	if err == nil {
		t.Fatal("expected error")
	}
	if status.Code(err) != codes.PermissionDenied {
		t.Errorf("expected PermissionDenied, got %v", status.Code(err))
	}
}

func TestCheckFileAccess_Permission_DBError(t *testing.T) {
	c, mock := newMock(t)
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).AddRow("alice", false))
	mock.ExpectQuery(`FROM team_file_links tfl`).
		WithArgs("file-1", "bob").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT can_read, can_write FROM permissions`).
		WithArgs("file-1", "bob").
		WillReturnError(sql.ErrConnDone)

	err := c.CheckFileAccess(context.Background(), "file-1", "bob", false)
	if status.Code(err) != codes.Internal {
		t.Errorf("expected Internal, got %v", status.Code(err))
	}
}
