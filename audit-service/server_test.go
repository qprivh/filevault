package main

import (
	"context"
	"database/sql"
	"testing"
	"time"

	pb "filevault/proto/audit"

	"github.com/DATA-DOG/go-sqlmock"
)

func newAuditTestServer(db *sql.DB) *auditServer {
	return &auditServer{store: newAuditStore(db)}
}

func TestLogAction_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("INSERT INTO audit_logs").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("log-uuid-1"))

	server := newAuditTestServer(db)
	resp, err := server.LogAction(context.Background(), &pb.LogActionRequest{
		UserId:     "user-1",
		Action:     "upload",
		ResourceId: "file-1",
		Details:    `{"filename":"doc.pdf"}`,
		IpAddress:  "192.168.1.1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.LogId != "log-uuid-1" {
		t.Errorf("expected log-uuid-1, got %s", resp.LogId)
	}
	if !resp.Success {
		t.Error("expected success true")
	}
}

func TestLogAction_DBError(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("INSERT INTO audit_logs").
		WillReturnError(sql.ErrConnDone)

	server := newAuditTestServer(db)
	_, err := server.LogAction(context.Background(), &pb.LogActionRequest{
		UserId: "user-1",
		Action: "login",
	})
	if err == nil {
		t.Error("expected db error")
	}
}

func TestLogAction_MinimalFields(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("INSERT INTO audit_logs").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("log-min"))

	server := newAuditTestServer(db)
	resp, err := server.LogAction(context.Background(), &pb.LogActionRequest{
		UserId: "user-1",
		Action: "login",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.LogId == "" {
		t.Error("expected log id")
	}
}

func TestGetUserLogs_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	rows := sqlmock.NewRows([]string{
		"id", "user_id", "action", "resource_id", "details", "ip_address", "created_at",
	}).
		AddRow("l1", "user-1", "login", "", "{}", "1.1.1.1", time.Now()).
		AddRow("l2", "user-1", "upload", "file-1", `{"name":"a"}`, "1.1.1.1", time.Now())

	mock.ExpectQuery("SELECT").
		WithArgs("user-1", 10).
		WillReturnRows(rows)

	server := newAuditTestServer(db)
	resp, err := server.GetUserLogs(context.Background(), &pb.GetUserLogsRequest{
		UserId: "user-1",
		Limit:  10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Logs) != 2 {
		t.Errorf("expected 2 logs, got %d", len(resp.Logs))
	}
}

func TestGetUserLogs_Empty(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT").
		WithArgs("nobody", 10).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "action", "resource_id", "details", "ip_address", "created_at",
		}))

	server := newAuditTestServer(db)
	resp, err := server.GetUserLogs(context.Background(), &pb.GetUserLogsRequest{
		UserId: "nobody",
		Limit:  10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Logs) != 0 {
		t.Error("expected 0 logs")
	}
}

func TestGetUserLogs_DefaultLimit(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT").
		WithArgs("user-1", 100). // default limit = 100
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "action", "resource_id", "details", "ip_address", "created_at",
		}))

	server := newAuditTestServer(db)
	_, err := server.GetUserLogs(context.Background(), &pb.GetUserLogsRequest{
		UserId: "user-1",
		Limit:  0, // 0 → default
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGetResourceLogs_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	rows := sqlmock.NewRows([]string{
		"id", "user_id", "action", "resource_id", "details", "ip_address", "created_at",
	}).AddRow("l1", "user-1", "upload", "file-1", "{}", "1.1.1.1", time.Now())

	mock.ExpectQuery("SELECT").
		WithArgs("file-1", 10).
		WillReturnRows(rows)

	server := newAuditTestServer(db)
	resp, err := server.GetResourceLogs(context.Background(), &pb.GetResourceLogsRequest{
		ResourceId: "file-1",
		Limit:      10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Logs) != 1 {
		t.Errorf("expected 1 log, got %d", len(resp.Logs))
	}
}

func TestQueryLogs_WithFilters(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	rows := sqlmock.NewRows([]string{
		"id", "user_id", "action", "resource_id", "details", "ip_address", "created_at",
	}).AddRow("l1", "user-1", "upload", "file-1", "{}", "1.1.1.1", time.Now())

	mock.ExpectQuery("SELECT").
		WillReturnRows(rows)

	server := newAuditTestServer(db)
	resp, err := server.QueryLogs(context.Background(), &pb.QueryLogsRequest{
		UserId: "user-1",
		Action: "upload",
		Limit:  10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Logs) != 1 {
		t.Errorf("expected 1 log, got %d", len(resp.Logs))
	}
}
