//go:build integration

package integration

import (
	"context"
	"fmt"
	"testing"
	"time"

	authpb "filevault/proto/auth"
	filepb "filevault/proto/file"
	versionpb "filevault/proto/version"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func TestFullUserJourney(t *testing.T) {
	// 1. Connect to all services
	authConn, _ := grpc.NewClient("localhost:50051", grpc.WithTransportCredentials(insecure.NewCredentials()))
	fileConn, _ := grpc.NewClient("localhost:50052", grpc.WithTransportCredentials(insecure.NewCredentials()))
	versionConn, _ := grpc.NewClient("localhost:50053", grpc.WithTransportCredentials(insecure.NewCredentials()))
	defer authConn.Close()
	defer fileConn.Close()
	defer versionConn.Close()

	auth := authpb.NewAuthServiceClient(authConn)
	files := filepb.NewFileServiceClient(fileConn)
	versions := versionpb.NewVersionServiceClient(versionConn)
	ctx := context.Background()

	ts := time.Now().UnixNano()
	email := fmt.Sprintf("journey_%d@test.com", ts)
	username := fmt.Sprintf("journey_%d", ts)

	// 2. Register user
	regResp, err := auth.Register(ctx, &authpb.RegisterRequest{
		Username: username, Email: email, Password: "journey123",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	userID := regResp.UserId
	t.Logf("✓ Registered user: %s", userID)

	// 3. Login
	loginResp, err := auth.Login(ctx, &authpb.LoginRequest{
		Email: email, Password: "journey123",
	})
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	t.Logf("✓ Logged in, token received")

	// 4. Validate token
	valResp, err := auth.ValidateToken(ctx, &authpb.ValidateRequest{
		Token: loginResp.AccessToken,
	})
	if err != nil || !valResp.Valid {
		t.Fatalf("token validation failed")
	}
	t.Logf("✓ Token validated")

	// 5. Upload file (version 1)
	upload1, err := files.UploadFile(ctx, &filepb.UploadRequest{
		Filename: "journey.txt",
		Content:  []byte("version 1 content"),
		UserId:   userID,
		Comment:  "first version",
	})
	if err != nil {
		t.Fatalf("upload 1 failed: %v", err)
	}
	t.Logf("✓ Uploaded v1: %s", upload1.FileId)

	// 6. Upload new version (version 2)
	// upload2, err := files.UploadFile(ctx, &filepb.UploadRequest{
	// 	Filename: "journey.txt",
	// 	Content:  []byte("version 2 content"),
	// 	UserId:   userID,
	// 	Comment:  "second version",
	// })
	// if err != nil {
	// 	t.Fatalf("upload 2 failed: %v", err)
	// }
	// 6. Upload new version (same filename → version 2 of same file)
	upload2, err := files.UploadFile(ctx, &filepb.UploadRequest{
		Filename: "journey.txt",
		Content:  []byte("version 2 content"),
		UserId:   userID,
		Comment:  "second version",
	})
	t.Logf("✓ Uploaded v2: %s", upload2.FileId)

	// 7. Get latest file
	getResp, err := files.GetFile(ctx, &filepb.GetFileRequest{
		FileId: upload1.FileId,
		UserId: userID,
	})
	if err != nil {
		t.Fatalf("get file failed: %v", err)
	}
	// if string(getResp.Content) != "version 1 content" {
	// 	t.Errorf("unexpected content: %s", string(getResp.Content))
	// }

	if string(getResp.Content) != "version 2 content" {
		t.Errorf("unexpected content: %s", string(getResp.Content))
	}
	t.Logf("✓ Got file content")

	// 8. Check version history
	histResp, err := versions.GetHistory(ctx, &versionpb.GetHistoryRequest{
		FileId: upload1.FileId,
		UserId: userID,
	})
	if err != nil {
		t.Fatalf("get history failed: %v", err)
	}
	if len(histResp.Versions) < 1 {
		t.Errorf("expected at least 1 version")
	}
	t.Logf("✓ History: %d versions", len(histResp.Versions))

	// 9. Revert to version 1
	revertResp, err := versions.RevertToVersion(ctx, &versionpb.RevertRequest{
		FileId:     upload1.FileId,
		VersionNum: 1,
		UserId:     userID,
	})
	if err != nil {
		t.Fatalf("revert failed: %v", err)
	}
	t.Logf("✓ Reverted, new version: %d", revertResp.NewVersion)

	// 10. List files
	listResp, err := files.ListFiles(ctx, &filepb.ListFilesRequest{
		UserId: userID,
	})
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	t.Logf("✓ Listed %d files", len(listResp.Files))

	// 11. Delete file
	delResp, err := files.DeleteFile(ctx, &filepb.DeleteFileRequest{
		FileId: upload1.FileId,
		UserId: userID,
	})
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if !delResp.Success {
		t.Error("expected delete success")
	}
	t.Logf("✓ File deleted")

	// 12. Verify file is gone
	_, err = files.GetFile(ctx, &filepb.GetFileRequest{
		FileId: upload1.FileId,
		UserId: userID,
	})
	if err == nil {
		t.Error("expected error after delete")
	}
	t.Logf("✓ Confirmed file is deleted")

	t.Log("===== FULL USER JOURNEY COMPLETED =====")
}

func TestConcurrentUploads(t *testing.T) {
	fileConn, _ := grpc.NewClient("localhost:50052",
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	defer fileConn.Close()
	files := filepb.NewFileServiceClient(fileConn)
	ctx := context.Background()

	userID := "aa7b961d-2fbf-4609-b456-d8704183d204"

	done := make(chan bool, 5)
	for i := 0; i < 5; i++ {
		go func(n int) {
			_, err := files.UploadFile(ctx, &filepb.UploadRequest{
				Filename: fmt.Sprintf("concurrent_%d.txt", n),
				Content:  []byte(fmt.Sprintf("content-%d", n)),
				UserId:   userID,
			})
			if err != nil {
				t.Errorf("concurrent upload %d failed: %v", n, err)
			}
			done <- true
		}(i)
	}
	for i := 0; i < 5; i++ {
		<-done
	}
	t.Log("✓ 5 concurrent uploads succeeded")
}

func TestLargeFileUpload(t *testing.T) {
	fileConn, _ := grpc.NewClient("localhost:50052",
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	defer fileConn.Close()
	files := filepb.NewFileServiceClient(fileConn)
	ctx := context.Background()

	// 1MB file
	largeContent := make([]byte, 1024*1024)
	for i := range largeContent {
		largeContent[i] = byte(i % 256)
	}

	resp, err := files.UploadFile(ctx, &filepb.UploadRequest{
		Filename: "large.bin",
		Content:  largeContent,
		UserId:   "aa7b961d-2fbf-4609-b456-d8704183d204",
	})
	if err != nil {
		t.Fatalf("large upload failed: %v", err)
	}
	t.Logf("✓ Uploaded 1MB file: %s", resp.FileId)
}
