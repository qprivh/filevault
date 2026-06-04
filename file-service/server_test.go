package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	pb "filevault/proto/file"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestUploadFile_EmptyContent(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Хэш пустого файла — пустой контент не находится в БД (новый)
	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)

	// Файла с таким именем нет
	mock.ExpectQuery("SELECT id FROM files WHERE name").
		WithArgs("empty.txt", "user-1").
		WillReturnError(sql.ErrNoRows)

	// Создаём новый файл
	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("empty-file-id"))

	mock.ExpectQuery("INSERT INTO file_versions").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("empty-v1"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "empty.txt",
		Content:  []byte{},
		UserId:   "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.FileHash == "" {
		t.Error("empty file should still have hash")
	}
	if resp.Status != "created" {
		t.Errorf("expected 'created', got '%s'", resp.Status)
	}
}

func TestUploadFile_LargeContent(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	largeContent := make([]byte, 1024*1024) // 1MB
	for i := range largeContent {
		largeContent[i] = byte(i % 256)
	}

	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("SELECT id FROM files WHERE name").
		WithArgs("large.bin", "user-1").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("large-file-id"))
	mock.ExpectQuery("INSERT INTO file_versions").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("large-v1"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "large.bin",
		Content:  largeContent,
		UserId:   "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "created" {
		t.Errorf("expected 'created', got '%s'", resp.Status)
	}
}
func TestGetFile_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "stored.txt")
	os.WriteFile(filePath, []byte("file content here"), 0644)

	mock.ExpectQuery("SELECT f.name, fv.file_path, fv.version_num").
		WillReturnRows(sqlmock.NewRows([]string{"name", "file_path", "version_num"}).
			AddRow("stored.txt", filePath, 1))

	server := &fileServer{db: db, storageRoot: tmpDir}
	resp, err := server.GetFile(context.Background(), &pb.GetFileRequest{
		FileId: "file-uuid",
		UserId: "user-uuid",
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Content) != "file content here" {
		t.Errorf("wrong content: %s", string(resp.Content))
	}
	if resp.Filename != "stored.txt" {
		t.Errorf("wrong filename: %s", resp.Filename)
	}
}

func TestGetFile_NotFound(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT f.name, fv.file_path, fv.version_num").
		WillReturnError(sql.ErrNoRows)

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	_, err := server.GetFile(context.Background(), &pb.GetFileRequest{
		FileId: "nonexistent",
		UserId: "user-uuid",
	})
	if err == nil {
		t.Error("expected not found error")
	}
}

func TestDeleteFile_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectExec("UPDATE files SET is_deleted").
		WillReturnResult(sqlmock.NewResult(0, 1))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.DeleteFile(context.Background(), &pb.DeleteFileRequest{
		FileId: "file-uuid",
		UserId: "owner-uuid",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Success {
		t.Error("expected success")
	}
}

func TestDeleteFile_NotOwner(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectExec("UPDATE files SET is_deleted").
		WillReturnResult(sqlmock.NewResult(0, 0))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	_, err := server.DeleteFile(context.Background(), &pb.DeleteFileRequest{
		FileId: "file-uuid",
		UserId: "not-owner",
	})
	if err == nil {
		t.Error("expected error when not owner")
	}
}

func TestListFiles_Empty(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT f.id, f.name, fv.version_num").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "version_num", "size_bytes", "owner_id",
		}))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.ListFiles(context.Background(), &pb.ListFilesRequest{
		UserId: "user-uuid",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Files) != 0 {
		t.Errorf("expected empty list, got %d", len(resp.Files))
	}
}

func TestListFiles_WithFiles(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT f.id, f.name, fv.version_num").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "version_num", "size_bytes", "owner_id",
		}).
			AddRow("f1", "doc.pdf", 1, 1024, "user-uuid").
			AddRow("f2", "image.png", 2, 2048, "user-uuid"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.ListFiles(context.Background(), &pb.ListFilesRequest{
		UserId: "user-uuid",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Files) != 2 {
		t.Errorf("expected 2 files, got %d", len(resp.Files))
	}
}

// Case 1: same name + same hash → duplicate
func TestUploadFile_Case1_DuplicateRejected(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Вычисляем реальный хэш контента
	content := []byte("same content")
	hashBytes := sha256.Sum256(content)
	realHash := hex.EncodeToString(hashBytes[:])

	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnRows(sqlmock.NewRows([]string{"file_path", "file_hash"}).
			AddRow("/storage/a/x.txt", realHash))

	mock.ExpectQuery("SELECT id FROM files WHERE name").
		WithArgs("doc.txt", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("existing-file"))

	// ВАЖНО: lastHash совпадает с реальным хэшем контента
	mock.ExpectQuery("SELECT version_num, file_hash FROM file_versions").
		WithArgs("existing-file").
		WillReturnRows(sqlmock.NewRows([]string{"version_num", "file_hash"}).
			AddRow(2, realHash))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "doc.txt",
		Content:  content,
		UserId:   "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "duplicate" {
		t.Errorf("expected status 'duplicate', got '%s'", resp.Status)
	}
	if resp.Version != 2 {
		t.Errorf("expected version stays at 2, got %d", resp.Version)
	}
}

// Case 2: same name + different hash → new version
func TestUploadFile_Case2_NewVersion(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)

	mock.ExpectQuery("SELECT id FROM files WHERE name").
		WithArgs("doc.txt", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("existing-file"))

	mock.ExpectQuery("SELECT version_num, file_hash FROM file_versions").
		WithArgs("existing-file").
		WillReturnRows(sqlmock.NewRows([]string{"version_num", "file_hash"}).
			AddRow(2, "old-different-hash"))

	mock.ExpectQuery("INSERT INTO file_versions").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("v3"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "doc.txt",
		Content:  []byte("new content"),
		UserId:   "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "new_version" {
		t.Errorf("expected status 'new_version', got '%s'", resp.Status)
	}
	if resp.Version != 3 {
		t.Errorf("expected version 3, got %d", resp.Version)
	}
}

// Case 3: different name + same hash → content_exists
func TestUploadFile_Case3_ContentExists(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	existingPath := t.TempDir() + "/existing.txt"
	os.WriteFile(existingPath, []byte("duplicated content"), 0644)

	// Хэш найден — есть файл с таким содержимым
	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnRows(sqlmock.NewRows([]string{"file_path", "file_hash"}).
			AddRow(existingPath, "matching-hash"))

	// Имени такого нет
	mock.ExpectQuery("SELECT id FROM files WHERE name").
		WithArgs("renamed.txt", "user-1").
		WillReturnError(sql.ErrNoRows)

	// Получаем имя существующего файла по хэшу для информирования
	mock.ExpectQuery("SELECT f.name FROM files").
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("original.txt"))

	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("new-file-id"))

	mock.ExpectQuery("INSERT INTO file_versions").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("v1"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "renamed.txt",
		Content:  []byte("duplicated content"),
		UserId:   "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "content_exists" {
		t.Errorf("expected status 'content_exists', got '%s'", resp.Status)
	}
	if resp.DuplicateOf != "original.txt" {
		t.Errorf("expected DuplicateOf 'original.txt', got '%s'", resp.DuplicateOf)
	}
}

// Case 4: different name + different hash → created
func TestUploadFile_Case4_Created(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)

	mock.ExpectQuery("SELECT id FROM files WHERE name").
		WithArgs("brand_new.txt", "user-1").
		WillReturnError(sql.ErrNoRows)

	mock.ExpectQuery("INSERT INTO files").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("new-file"))

	mock.ExpectQuery("INSERT INTO file_versions").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("v1"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename: "brand_new.txt",
		Content:  []byte("brand new content"),
		UserId:   "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "created" {
		t.Errorf("expected status 'created', got '%s'", resp.Status)
	}
	if resp.Version != 1 {
		t.Errorf("expected version 1, got %d", resp.Version)
	}
}

func TestUploadFile_Conflict_BasedOnOutdated(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	// Дедуп не находит
	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)

	// Файл с таким именем есть
	mock.ExpectQuery("SELECT id FROM files WHERE name").
		WithArgs("doc.txt", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("file-1"))

	// Текущая версия = 5
	mock.ExpectQuery("SELECT version_num, file_hash FROM file_versions").
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"version_num", "file_hash"}).
			AddRow(5, "old-hash"))

	// Клиент основался на версии 3 — это конфликт
	// conflict client = nil → Detect возвращает ("", nil), conflict не создаётся
	// Без conflict-клиента поток идёт в обычный new_version

	mock.ExpectQuery("INSERT INTO file_versions").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("v6"))

	server := &fileServer{db: db, storageRoot: t.TempDir(), conflict: nil}
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename:       "doc.txt",
		Content:        []byte("my edit"),
		UserId:         "user-1",
		BasedOnVersion: 3, // устаревшая
	})
	if err != nil {
		t.Fatal(err)
	}
	// Без conflict-клиента — обычное обновление версии
	if resp.Status != "new_version" {
		t.Errorf("without conflict client expected new_version, got %s", resp.Status)
	}
}

func TestUploadFile_NoConflict_BasedOnCurrent(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT file_path, file_hash FROM file_versions WHERE file_hash").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("SELECT id FROM files WHERE name").
		WithArgs("doc.txt", "user-1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("file-1"))
	mock.ExpectQuery("SELECT version_num, file_hash FROM file_versions").
		WithArgs("file-1").
		WillReturnRows(sqlmock.NewRows([]string{"version_num", "file_hash"}).
			AddRow(5, "old-hash"))
	mock.ExpectQuery("INSERT INTO file_versions").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("v6"))

	server := &fileServer{db: db, storageRoot: t.TempDir()}
	resp, err := server.UploadFile(context.Background(), &pb.UploadRequest{
		Filename:       "doc.txt",
		Content:        []byte("update"),
		UserId:         "user-1",
		BasedOnVersion: 5, // совпадает с текущей — нет конфликта
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != "new_version" {
		t.Errorf("expected new_version (no conflict), got %s", resp.Status)
	}
}

func TestListSharedFiles_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	rows := sqlmock.NewRows([]string{
		"file_id", "filename", "version", "size", "owner_id", "owner_name",
		"can_read", "can_write", "can_delete", "can_share",
	}).
		AddRow("f1", "shared1.txt", 2, 1024, "owner1", "alice", true, false, false, false).
		AddRow("f2", "shared2.pdf", 1, 2048, "owner2", "bob", true, true, false, false)

	mock.ExpectQuery("SELECT").
		WithArgs("user-1").
		WillReturnRows(rows)

	server := &fileServer{db: db}
	resp, err := server.ListSharedFiles(context.Background(), &pb.ListSharedFilesRequest{
		UserId: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Files) != 2 {
		t.Errorf("expected 2, got %d", len(resp.Files))
	}
}

func TestListSharedFiles_Empty(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT").
		WithArgs("loner").
		WillReturnRows(sqlmock.NewRows([]string{
			"file_id", "filename", "version", "size", "owner_id", "owner_name",
			"can_read", "can_write", "can_delete", "can_share",
		}))

	server := &fileServer{db: db}
	resp, err := server.ListSharedFiles(context.Background(), &pb.ListSharedFilesRequest{
		UserId: "loner",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Files) != 0 {
		t.Errorf("expected 0, got %d", len(resp.Files))
	}
}
