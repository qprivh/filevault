package main

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"filevault/internal/audit"
	pb "filevault/proto/permission"

	"github.com/DATA-DOG/go-sqlmock"
)

func newPermTestServer(db *sql.DB) *permissionServer {
	return &permissionServer{store: newPermStore(db), audit: audit.NewClient()}
}

// ===== GrantPermission =====

func TestGrantPermission_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Проверка что grantor — owner файла ИЛИ имеет can_share
	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	mock.ExpectQuery("INSERT INTO permissions").
		WithArgs("user-1", "file-1", "file", true, false, false, false, "owner-1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("perm-uuid"))

	server := newPermTestServer(db)
	resp, err := server.GrantPermission(context.Background(), &pb.GrantPermissionRequest{
		UserId:       "user-1",
		ResourceId:   "file-1",
		ResourceType: "file",
		Perms:        &pb.Perms{CanRead: true},
		GrantedBy:    "owner-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Id != "perm-uuid" {
		t.Errorf("expected perm-uuid, got %s", resp.Id)
	}
	if !resp.Success {
		t.Error("expected success")
	}
}

func TestGrantPermission_NoAuthority(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Grantor НЕ owner и не имеет can_share
	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	server := newPermTestServer(db)
	_, err := server.GrantPermission(context.Background(), &pb.GrantPermissionRequest{
		UserId:       "user-1",
		ResourceId:   "file-1",
		ResourceType: "file",
		Perms:        &pb.Perms{CanRead: true},
		GrantedBy:    "intruder",
	})
	if err == nil {
		t.Error("expected permission denied")
	}
}

func TestGrantPermission_InvalidResourceType(t *testing.T) {
	db, _, _ := sqlmock.New()
	defer db.Close()

	server := newPermTestServer(db)
	_, err := server.GrantPermission(context.Background(), &pb.GrantPermissionRequest{
		UserId:       "user-1",
		ResourceId:   "x",
		ResourceType: "team", // невалидный
		Perms:        &pb.Perms{CanRead: true},
		GrantedBy:    "owner",
	})
	if err == nil {
		t.Error("expected invalid argument")
	}
}

// ===== RevokePermission =====

func TestRevokePermission_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Только owner или granted_by может revoke
	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	mock.ExpectExec("DELETE FROM permissions").
		WithArgs("user-1", "file-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	server := newPermTestServer(db)
	resp, err := server.RevokePermission(context.Background(), &pb.RevokePermissionRequest{
		UserId:     "user-1",
		ResourceId: "file-1",
		RevokedBy:  "owner",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Success {
		t.Error("expected success")
	}
}

func TestRevokePermission_NotFound(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	mock.ExpectExec("DELETE FROM permissions").
		WillReturnResult(sqlmock.NewResult(0, 0))

	server := newPermTestServer(db)
	_, err := server.RevokePermission(context.Background(), &pb.RevokePermissionRequest{
		UserId:     "user-1",
		ResourceId: "nonexistent",
		RevokedBy:  "owner",
	})
	if err == nil {
		t.Error("expected not found")
	}
}

// ===== CheckPermission =====

func TestCheckPermission_OwnerHasFullAccess(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Юзер — owner файла
	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	server := newPermTestServer(db)
	resp, err := server.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		UserId:     "owner-1",
		ResourceId: "file-1",
		Action:     "delete",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Allowed {
		t.Error("owner should have all permissions")
	}
}

func TestCheckPermission_GrantedRead(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Не owner
	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	// Есть explicit permission на read
	mock.ExpectQuery("SELECT can_read, can_write, can_delete, can_share FROM permissions").
		WillReturnRows(sqlmock.NewRows([]string{"can_read", "can_write", "can_delete", "can_share"}).
			AddRow(true, false, false, false))

	server := newPermTestServer(db)
	resp, err := server.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		UserId:     "user-1",
		ResourceId: "file-1",
		Action:     "read",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Allowed {
		t.Error("expected allowed for read")
	}
}

func TestCheckPermission_DeniedWrite(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	mock.ExpectQuery("SELECT can_read, can_write, can_delete, can_share FROM permissions").
		WillReturnRows(sqlmock.NewRows([]string{"can_read", "can_write", "can_delete", "can_share"}).
			AddRow(true, false, false, false))

	server := newPermTestServer(db)
	resp, err := server.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		UserId:     "user-1",
		ResourceId: "file-1",
		Action:     "write",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Allowed {
		t.Error("expected denied for write")
	}
}

func TestCheckPermission_NoPermissionsAtAll(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	mock.ExpectQuery("SELECT can_read, can_write, can_delete, can_share FROM permissions").
		WillReturnError(sql.ErrNoRows)

	server := newPermTestServer(db)
	resp, err := server.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		UserId:     "outsider",
		ResourceId: "file-1",
		Action:     "read",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Allowed {
		t.Error("expected denied without permissions")
	}
}

func TestCheckPermission_InvalidAction(t *testing.T) {
	db, _, _ := sqlmock.New()
	defer db.Close()

	server := newPermTestServer(db)
	_, err := server.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		UserId:     "user-1",
		ResourceId: "file-1",
		Action:     "hack",
	})
	if err == nil {
		t.Error("expected invalid action error")
	}
}

// ===== UpdatePermission =====

func TestUpdatePermission_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	mock.ExpectExec("UPDATE permissions SET").
		WithArgs(true, true, false, false, "user-1", "file-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	server := newPermTestServer(db)
	resp, err := server.UpdatePermission(context.Background(), &pb.UpdatePermissionRequest{
		UserId:     "user-1",
		ResourceId: "file-1",
		Perms:      &pb.Perms{CanRead: true, CanWrite: true},
		UpdatedBy:  "owner",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Success {
		t.Error("expected success")
	}
}

// ===== ListResourcePermissions =====

func TestListResourcePermissions_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Requester имеет can_share
	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	rows := sqlmock.NewRows([]string{
		"id", "user_id", "resource_id", "resource_type",
		"can_read", "can_write", "can_delete", "can_share",
		"granted_by", "granted_at", "username", "email",
	}).
		AddRow("p1", "u1", "file-1", "file", true, false, false, false, "owner", time.Now(), "alice", "alice@test.com").
		AddRow("p2", "u2", "file-1", "file", true, true, false, false, "owner", time.Now(), "bob", "bob@test.com")

	mock.ExpectQuery("SELECT p\\.id").
		WithArgs("file-1").
		WillReturnRows(rows)

	server := newPermTestServer(db)
	resp, err := server.ListResourcePermissions(context.Background(), &pb.ListResourcePermissionsRequest{
		ResourceId:  "file-1",
		RequesterId: "owner",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Permissions) != 2 {
		t.Errorf("expected 2 permissions, got %d", len(resp.Permissions))
	}
}

func TestListResourcePermissions_NoAccess(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	server := newPermTestServer(db)
	_, err := server.ListResourcePermissions(context.Background(), &pb.ListResourcePermissionsRequest{
		ResourceId:  "file-1",
		RequesterId: "stranger",
	})
	if err == nil {
		t.Error("expected permission denied")
	}
}

// ===== ListUserPermissions =====

func TestListUserPermissions_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	rows := sqlmock.NewRows([]string{
		"id", "user_id", "resource_id", "resource_type",
		"can_read", "can_write", "can_delete", "can_share",
		"granted_by", "granted_at", "username", "email",
	}).
		AddRow("p1", "user-1", "file-1", "file", true, false, false, false, "o1", time.Now(), "u", "u@test.com").
		AddRow("p2", "user-1", "file-2", "file", true, true, false, false, "o2", time.Now(), "u", "u@test.com")

	mock.ExpectQuery("SELECT p.id").
		WithArgs("user-1").
		WillReturnRows(rows)

	server := newPermTestServer(db)
	resp, err := server.ListUserPermissions(context.Background(), &pb.ListUserPermissionsRequest{
		UserId: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Permissions) != 2 {
		t.Errorf("expected 2 permissions, got %d", len(resp.Permissions))
	}
}

func TestListUserPermissions_Empty(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT p\\.id").
		WithArgs("loner").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "resource_id", "resource_type",
			"can_read", "can_write", "can_delete", "can_share",
			"granted_by", "granted_at", "username", "email",
		}))

	server := newPermTestServer(db)
	resp, err := server.ListUserPermissions(context.Background(), &pb.ListUserPermissionsRequest{
		UserId: "loner",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Permissions) != 0 {
		t.Errorf("expected 0, got %d", len(resp.Permissions))
	}
}
