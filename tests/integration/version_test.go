//go:build integration

package integration

import (
	"context"
	"testing"

	filepb "filevault/proto/file"
	versionpb "filevault/proto/version"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func versionClient(t *testing.T) versionpb.VersionServiceClient {
	conn, err := grpc.NewClient("localhost:50053",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("failed to connect: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return versionpb.NewVersionServiceClient(conn)
}

func TestGetHistory(t *testing.T) {
	fClient := fileClient(t)
	vClient := versionClient(t)
	ctx := context.Background()

	// Загружаем файл дважды — создаём 2 версии
	upload1, err := fClient.UploadFile(ctx, &filepb.UploadRequest{
		Filename: "versioned.txt",
		Content:  []byte("version 1 content"),
		UserId:   "aa7b961d-2fbf-4609-b456-d8704183d204",
		Comment:  "initial version",
	})
	if err != nil {
		t.Fatalf("first upload failed: %v", err)
	}

	_, err = fClient.UploadFile(ctx, &filepb.UploadRequest{
		Filename: "versioned.txt",
		Content:  []byte("version 2 content"),
		UserId:   "aa7b961d-2fbf-4609-b456-d8704183d204",
		Comment:  "second version",
	})
	if err != nil {
		t.Fatalf("second upload failed: %v", err)
	}

	// Получаем историю
	histResp, err := vClient.GetHistory(ctx, &versionpb.GetHistoryRequest{
		FileId: upload1.FileId,
		UserId: "aa7b961d-2fbf-4609-b456-d8704183d204",
	})
	if err != nil {
		t.Fatalf("GetHistory failed: %v", err)
	}
	if len(histResp.Versions) < 1 {
		t.Fatalf("expected at least 1 version, got %d", len(histResp.Versions))
	}
	t.Logf("History: %d versions found", len(histResp.Versions))
}

func TestRevertToVersion(t *testing.T) {
	fClient := fileClient(t)
	vClient := versionClient(t)
	ctx := context.Background()

	// Загружаем файл
	upload, err := fClient.UploadFile(ctx, &filepb.UploadRequest{
		Filename: "revert_test.txt",
		Content:  []byte("original content"),
		UserId:   "aa7b961d-2fbf-4609-b456-d8704183d204",
		Comment:  "original",
	})
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}

	// Откатываемся к версии 1
	revertResp, err := vClient.RevertToVersion(ctx, &versionpb.RevertRequest{
		FileId:     upload.FileId,
		VersionNum: 1,
		UserId:     "aa7b961d-2fbf-4609-b456-d8704183d204",
	})
	if err != nil {
		t.Fatalf("RevertToVersion failed: %v", err)
	}
	if revertResp.NewVersion <= 1 {
		t.Errorf("expected new version > 1, got %d", revertResp.NewVersion)
	}
	t.Logf("Reverted to v1, new version = %d", revertResp.NewVersion)
}
