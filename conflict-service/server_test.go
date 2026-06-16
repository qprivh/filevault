package main

import (
	"context"
	"database/sql"
	"testing"
	"time"

	pb "filevault/proto/conflict"

	"github.com/DATA-DOG/go-sqlmock"
)

// ===== DetectConflict =====

func TestDetectConflict_Created(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// based_on=1, current=2 → конфликт
	mock.ExpectQuery("INSERT INTO conflicts").
		WithArgs("file-1", "user-1", int32(1), int32(2),
			sqlmock.AnyArg(), "hash123").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("conflict-uuid"))

	server := &conflictServer{db: db}
	resp, err := server.DetectConflict(context.Background(), &pb.DetectConflictRequest{
		FileId:         "file-1",
		UserId:         "user-1",
		BasedOnVersion: 1,
		CurrentVersion: 2,
		Content:        []byte("my edits"),
		ContentHash:    "hash123",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Created {
		t.Error("expected created=true")
	}
	if resp.ConflictId != "conflict-uuid" {
		t.Errorf("expected conflict-uuid, got %s", resp.ConflictId)
	}
}

func TestDetectConflict_NoConflict_SameVersion(t *testing.T) {
	db, _, _ := sqlmock.New()
	defer db.Close()

	server := &conflictServer{db: db}
	resp, err := server.DetectConflict(context.Background(), &pb.DetectConflictRequest{
		FileId:         "file-1",
		UserId:         "user-1",
		BasedOnVersion: 2,
		CurrentVersion: 2, // не было новых версий — нет конфликта
		Content:        []byte("data"),
		ContentHash:    "h",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Created {
		t.Error("expected created=false when versions match")
	}
}

func TestDetectConflict_DBError(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("INSERT INTO conflicts").
		WillReturnError(sql.ErrConnDone)

	server := &conflictServer{db: db}
	_, err := server.DetectConflict(context.Background(), &pb.DetectConflictRequest{
		FileId:         "file-1",
		UserId:         "user-1",
		BasedOnVersion: 1,
		CurrentVersion: 2,
		Content:        []byte("x"),
		ContentHash:    "h",
	})
	if err == nil {
		t.Error("expected db error")
	}
}

// ===== GetConflict =====

func TestGetConflict_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT").
		WithArgs("conflict-1", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "file_id", "user_id", "based_on_version", "current_version",
			"conflicting_content", "conflicting_hash", "status",
			"resolution", "resolved_version", "detected_at", "resolved_at",
		}).AddRow(
			"conflict-1", "file-1", "user-1", 1, 2,
			[]byte("my content"), "hash123", "detected",
			nil, nil, time.Now(), nil,
		))

	server := &conflictServer{db: db}
	resp, err := server.GetConflict(context.Background(), &pb.GetConflictRequest{
		ConflictId: "conflict-1",
		UserId:     "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Conflict.Status != "detected" {
		t.Errorf("expected status detected, got %s", resp.Conflict.Status)
	}
	if string(resp.ConflictingContent) != "my content" {
		t.Errorf("unexpected content")
	}
}

func TestGetConflict_NotFound(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT").
		WithArgs("nonexistent", "user-1").
		WillReturnError(sql.ErrNoRows)

	server := &conflictServer{db: db}
	_, err := server.GetConflict(context.Background(), &pb.GetConflictRequest{
		ConflictId: "nonexistent",
		UserId:     "user-1",
	})
	if err == nil {
		t.Error("expected not found")
	}
}

// ===== ListUserConflicts =====

func TestListUserConflicts_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	rows := sqlmock.NewRows([]string{
		"id", "file_id", "user_id", "based_on_version", "current_version",
		"conflicting_hash", "status", "resolution", "resolved_version",
		"detected_at", "resolved_at",
	}).
		AddRow("c1", "f1", "u1", 1, 2, "h1", "detected", nil, nil, time.Now(), nil).
		AddRow("c2", "f2", "u1", 1, 3, "h2", "detected", nil, nil, time.Now(), nil)

	mock.ExpectQuery("SELECT").
		WithArgs("user-1").
		WillReturnRows(rows)

	server := &conflictServer{db: db}
	resp, err := server.ListUserConflicts(context.Background(), &pb.ListUserConflictsRequest{
		UserId: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Conflicts) != 2 {
		t.Errorf("expected 2 conflicts, got %d", len(resp.Conflicts))
	}
}

func TestListUserConflicts_StatusFilter(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT").
		WithArgs("user-1", "resolved").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "file_id", "user_id", "based_on_version", "current_version",
			"conflicting_hash", "status", "resolution", "resolved_version",
			"detected_at", "resolved_at",
		}).AddRow("c1", "f1", "u1", 1, 2, "h", "resolved", "keep_mine", 3, time.Now(), time.Now()))

	server := &conflictServer{db: db}
	resp, err := server.ListUserConflicts(context.Background(), &pb.ListUserConflictsRequest{
		UserId: "user-1",
		Status: "resolved",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Conflicts) != 1 {
		t.Errorf("expected 1, got %d", len(resp.Conflicts))
	}
}

// ===== ListFileConflicts =====

func TestListFileConflicts_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT").
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "file_id", "user_id", "based_on_version", "current_version",
			"conflicting_hash", "status", "resolution", "resolved_version",
			"detected_at", "resolved_at",
		}).AddRow("c1", "file-1", "u1", 1, 2, "h", "detected", nil, nil, time.Now(), nil))

	server := &conflictServer{db: db}
	resp, err := server.ListFileConflicts(context.Background(), &pb.ListFileConflictsRequest{
		FileId: "file-1",
		UserId: "u1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Conflicts) != 1 {
		t.Errorf("expected 1, got %d", len(resp.Conflicts))
	}
}

// ===== ResolveConflict =====

func TestResolveConflict_KeepMine(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT file_id, current_version, conflicting_content").
		WithArgs("conflict-1", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"file_id", "current_version", "conflicting_content", "conflicting_hash", "status",
		}).AddRow("file-1", 5, []byte("my content"), "myhash", "detected"))
	mock.ExpectQuery("SELECT COALESCE").
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(5))
	mock.ExpectExec("INSERT INTO file_versions").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE conflicts").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	server := &conflictServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.ResolveConflict(context.Background(), &pb.ResolveConflictRequest{
		ConflictId: "conflict-1",
		UserId:     "user-1",
		Resolution: "keep_mine",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Success {
		t.Error("expected success")
	}
	if resp.ResolvedVersion != 6 {
		t.Errorf("expected resolved_version 6, got %d", resp.ResolvedVersion)
	}
}

func TestResolveConflict_KeepTheirs(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT file_id, current_version, conflicting_content").
		WithArgs("conflict-1", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"file_id", "current_version", "conflicting_content", "conflicting_hash", "status",
		}).AddRow("file-1", 4, []byte("my content"), "myhash", "detected"))
	mock.ExpectExec("UPDATE conflicts").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	server := &conflictServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.ResolveConflict(context.Background(), &pb.ResolveConflictRequest{
		ConflictId: "conflict-1",
		UserId:     "user-1",
		Resolution: "keep_theirs",
	})
	if err != nil {
		t.Fatal(err)
	}
	// keep_theirs не создаёт новую версию — остаётся текущая
	if resp.ResolvedVersion != 4 {
		t.Errorf("expected resolved_version 4, got %d", resp.ResolvedVersion)
	}
}

func TestResolveConflict_InvalidResolution(t *testing.T) {
	db, _, _ := sqlmock.New()
	defer db.Close()

	server := &conflictServer{db: db}
	_, err := server.ResolveConflict(context.Background(), &pb.ResolveConflictRequest{
		ConflictId: "c-1",
		UserId:     "u-1",
		Resolution: "fight", // невалидно
	})
	if err == nil {
		t.Error("expected invalid argument")
	}
}

func TestResolveConflict_NotFound(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT file_id, current_version, conflicting_content").
		WithArgs("nonexistent", "user-1").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()

	server := &conflictServer{db: db, storageRoot: t.TempDir()}
	_, err := server.ResolveConflict(context.Background(), &pb.ResolveConflictRequest{
		ConflictId: "nonexistent",
		UserId:     "user-1",
		Resolution: "keep_theirs",
	})
	if err == nil {
		t.Error("expected not found")
	}
}

func TestResolveConflict_MergedRequiresContent(t *testing.T) {
	db, _, _ := sqlmock.New()
	defer db.Close()

	server := &conflictServer{db: db}
	_, err := server.ResolveConflict(context.Background(), &pb.ResolveConflictRequest{
		ConflictId:    "c-1",
		UserId:        "u-1",
		Resolution:    "merged",
		MergedContent: []byte{}, // пусто — должна быть ошибка
	})
	if err == nil {
		t.Error("expected error: merged resolution requires content")
	}
}

// ===== AbandonConflict =====

func TestAbandonConflict_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectExec("UPDATE conflicts").
		WithArgs("abandoned", sqlmock.AnyArg(), "conflict-1", "user-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	server := &conflictServer{db: db}
	resp, err := server.AbandonConflict(context.Background(), &pb.AbandonConflictRequest{
		ConflictId: "conflict-1",
		UserId:     "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Success {
		t.Error("expected success")
	}
}

func TestAbandonConflict_NotFound(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectExec("UPDATE conflicts").
		WillReturnResult(sqlmock.NewResult(0, 0))

	server := &conflictServer{db: db}
	_, err := server.AbandonConflict(context.Background(), &pb.AbandonConflictRequest{
		ConflictId: "nonexistent",
		UserId:     "user-1",
	})
	if err == nil {
		t.Error("expected not found")
	}
}
