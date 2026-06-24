package main

import (
	"context"
	"database/sql"
	"testing"
	"time"

	pb "filevault/proto/conflict"

	"github.com/DATA-DOG/go-sqlmock"
)

func newConflictTestServer(db *sql.DB) *conflictServer {
	return &conflictServer{store: newConflictStore(db), }
}

// ===== DetectConflict =====

func TestDetectConflict_Created(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// based_on=1, current=2 → конфликт
	mock.ExpectQuery("INSERT INTO conflicts").
		WithArgs("file-1", "user-1", int32(1), int32(2),
			sqlmock.AnyArg(), "hash123").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("conflict-uuid"))

	server := newConflictTestServer(db)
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

	server := newConflictTestServer(db)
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

	server := newConflictTestServer(db)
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

	server := newConflictTestServer(db)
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

	server := newConflictTestServer(db)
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

	server := newConflictTestServer(db)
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

	server := newConflictTestServer(db)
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

	// 0.4 — Owner check passes
	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).
			AddRow("u1", false))

	mock.ExpectQuery(`SELECT id, file_id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "file_id", "user_id", "based_on_version", "current_version",
			"conflicting_hash", "status", "resolution", "resolved_version",
			"detected_at", "resolved_at",
		}).AddRow("c1", "file-1", "u1", 1, 2, "h", "detected", nil, nil, time.Now(), nil))

	server := newConflictTestServer(db)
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

// 0.4 — Non-owner cannot list file conflicts
func TestListFileConflicts_AccessDenied_NotOwner(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"owner_id", "is_deleted"}).
			AddRow("alice", false))

	server := newConflictTestServer(db)
	_, err := server.ListFileConflicts(context.Background(), &pb.ListFileConflictsRequest{
		FileId: "file-1",
		UserId: "bob",
	})
	if err == nil {
		t.Error("expected PermissionDenied for non-owner")
	}
}

func TestListFileConflicts_FileNotFound(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery(`SELECT owner_id, is_deleted FROM files WHERE id`).
		WithArgs("missing").
		WillReturnError(sql.ErrNoRows)

	server := newConflictTestServer(db)
	_, err := server.ListFileConflicts(context.Background(), &pb.ListFileConflictsRequest{
		FileId: "missing",
		UserId: "u1",
	})
	if err == nil {
		t.Error("expected NotFound")
	}
}

// ===== ResolveConflict =====

func TestResolveConflict_KeepMine(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectExec("UPDATE conflicts").
		WithArgs("resolved", "keep_mine", sqlmock.AnyArg(),
			"conflict-1", "user-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	server := newConflictTestServer(db)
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
}

func TestResolveConflict_InvalidResolution(t *testing.T) {
	db, _, _ := sqlmock.New()
	defer db.Close()

	server := newConflictTestServer(db)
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

	mock.ExpectExec("UPDATE conflicts").
		WillReturnResult(sqlmock.NewResult(0, 0))

	server := newConflictTestServer(db)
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

	server := newConflictTestServer(db)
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

	server := newConflictTestServer(db)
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

	server := newConflictTestServer(db)
	_, err := server.AbandonConflict(context.Background(), &pb.AbandonConflictRequest{
		ConflictId: "nonexistent",
		UserId:     "user-1",
	})
	if err == nil {
		t.Error("expected not found")
	}
}
