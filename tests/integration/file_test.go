//go:build integration

package integration

import (
	"context"
	"testing"

	pb "filevault/proto/file"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func fileClient(t *testing.T) pb.FileServiceClient {
	conn, err := grpc.NewClient("localhost:50052",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("failed to connect: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return pb.NewFileServiceClient(conn)
}

func TestFileUploadAndGet(t *testing.T) {
	client := fileClient(t)
	ctx := context.Background()

	// Upload
	uploadResp, err := client.UploadFile(ctx, &pb.UploadRequest{
		Filename: "integration_test.txt",
		Content:  []byte("integration test content"),
		UserId:   "aa7b961d-2fbf-4609-b456-d8704183d204",
		Comment:  "integration test",
	})
	if err != nil {
		t.Fatalf("UploadFile failed: %v", err)
	}
	if uploadResp.FileId == "" {
		t.Fatal("expected file ID")
	}
	if uploadResp.FileHash == "" {
		t.Fatal("expected file hash")
	}
	t.Logf("Uploaded: FileID=%s Version=%d", uploadResp.FileId, uploadResp.Version)

	// GetFile
	getResp, err := client.GetFile(ctx, &pb.GetFileRequest{
		FileId: uploadResp.FileId,
		UserId: "aa7b961d-2fbf-4609-b456-d8704183d204",
	})
	if err != nil {
		t.Fatalf("GetFile failed: %v", err)
	}
	if string(getResp.Content) != "integration test content" {
		t.Errorf("content mismatch: got %s", string(getResp.Content))
	}
	t.Logf("Retrieved: %s v%d", getResp.Filename, getResp.Version)
}

func TestFileDeduplication(t *testing.T) {
	client := fileClient(t)
	ctx := context.Background()

	content := []byte("duplicate content for dedup test")

	upload1, err := client.UploadFile(ctx, &pb.UploadRequest{
		Filename: "file_a.txt",
		Content:  content,
		UserId:   "aa7b961d-2fbf-4609-b456-d8704183d204",
	})
	if err != nil {
		t.Fatalf("first upload failed: %v", err)
	}

	upload2, err := client.UploadFile(ctx, &pb.UploadRequest{
		Filename: "file_b.txt",
		Content:  content,
		UserId:   "aa7b961d-2fbf-4609-b456-d8704183d204",
	})
	if err != nil {
		t.Fatalf("second upload failed: %v", err)
	}

	if upload1.FileHash != upload2.FileHash {
		t.Error("expected same hash for identical content")
	}
	if upload1.FileId == upload2.FileId {
		t.Error("expected different file IDs")
	}
	t.Logf("Deduplication OK: same hash=%s", upload1.FileHash)
}

func TestFileDelete(t *testing.T) {
	client := fileClient(t)
	ctx := context.Background()

	upload, err := client.UploadFile(ctx, &pb.UploadRequest{
		Filename: "to_delete.txt",
		Content:  []byte("delete me"),
		UserId:   "aa7b961d-2fbf-4609-b456-d8704183d204",
	})
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}

	delResp, err := client.DeleteFile(ctx, &pb.DeleteFileRequest{
		FileId: upload.FileId,
		UserId: "aa7b961d-2fbf-4609-b456-d8704183d204",
	})
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if !delResp.Success {
		t.Error("expected success=true")
	}

	// Проверяем что файл недоступен после удаления
	_, err = client.GetFile(ctx, &pb.GetFileRequest{
		FileId: upload.FileId,
	})
	if err == nil {
		t.Error("expected error for deleted file")
	}
	t.Log("Soft delete works correctly")
}
