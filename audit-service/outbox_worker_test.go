package main

import (
	"context"
	"database/sql/driver"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestProcessBatch_EmptyOutbox(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT id, user_id, action, resource_id, details FROM audit_outbox`).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "action", "resource_id", "details"}))

	w := &OutboxWorker{db: db, interval: 0, batch: 100}
	n, err := w.processBatch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("expected 0, got %d", n)
	}
}

func TestProcessBatch_SingleEvent(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT id, user_id, action, resource_id, details FROM audit_outbox`).
		WithArgs(100).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "action", "resource_id", "details"}).
			AddRow("evt-1", "user-1", "revert", "file-1", `{"version":1}`))

	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO audit_logs`).
		WithArgs("user-1", "revert", "file-1", `{"version":1}`).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE audit_outbox SET processed_at`).
		WithArgs("evt-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	w := &OutboxWorker{db: db, interval: 0, batch: 100}
	n, err := w.processBatch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("expected 1, got %d", n)
	}
}

func TestProcessBatch_EventWithNullResource(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT id, user_id, action, resource_id, details FROM audit_outbox`).
		WithArgs(100).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "action", "resource_id", "details"}).
			AddRow("evt-2", "user-1", "register", nil, nil))

	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO audit_logs`).
		WithArgs("user-1", "register", nil, "{}").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE audit_outbox SET processed_at`).
		WithArgs("evt-2").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	w := &OutboxWorker{db: db, interval: 0, batch: 100}
	n, err := w.processBatch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("expected 1, got %d", n)
	}
}

type alwaysFail struct{}

func (alwaysFail) Match(v driver.Value) bool { return false }

func TestProcessBatch_InsertAuditLogsFails_Continues(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT id, user_id, action, resource_id, details FROM audit_outbox`).
		WithArgs(100).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "action", "resource_id", "details"}).
			AddRow("evt-1", "user-1", "login", nil, `{}`).
			AddRow("evt-2", "user-2", "upload_created", "file-2", `{"filename":"x.txt"}`))

	// evt-1 — INSERT fails
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO audit_logs`).
		WillReturnError(sqlmock.ErrCancelled)
	mock.ExpectRollback()

	// evt-2 — succeeds
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO audit_logs`).
		WithArgs("user-2", "upload_created", "file-2", `{"filename":"x.txt"}`).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE audit_outbox SET processed_at`).
		WithArgs("evt-2").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	w := &OutboxWorker{db: db, interval: 0, batch: 100}
	n, err := w.processBatch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("expected 2 (both attempted), got %d", n)
	}
}

func TestProcessBatch_UpdateProcessedAtFails_Continues(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT id, user_id, action, resource_id, details FROM audit_outbox`).
		WithArgs(100).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "action", "resource_id", "details"}).
			AddRow("evt-1", "user-1", "delete", "file-1", `{}`))

	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO audit_logs`).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE audit_outbox SET processed_at`).
		WillReturnError(sqlmock.ErrCancelled)
	mock.ExpectRollback()

	w := &OutboxWorker{db: db, interval: 0, batch: 100}
	n, err := w.processBatch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("expected 1 (attempted), got %d", n)
	}
}

func TestProcessBatch_QueryError(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT id, user_id, action, resource_id, details FROM audit_outbox`).
		WithArgs(100).
		WillReturnError(sqlmock.ErrCancelled)

	w := &OutboxWorker{db: db, interval: 0, batch: 100}
	_, err := w.processBatch(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
}
