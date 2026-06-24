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

func TestFileDeduplication(t *testing.T) {
	client := fileClient(t)
	userID := testUser(t)
	ctx := context.Background()

	content := []byte("duplicate content for dedup test")

	upload1, err := client.UploadFile(ctx, &pb.UploadRequest{
		Filename: "file_a.txt",
		Content:  content,
		UserId:   userID,
	})
	if err != nil {
		t.Fatalf("first upload failed: %v", err)
	}

	upload2, err := client.UploadFile(ctx, &pb.UploadRequest{
		Filename: "file_b.txt",
		Content:  content,
		UserId:   userID,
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
