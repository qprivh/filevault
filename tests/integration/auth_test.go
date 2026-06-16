//go:build integration

package integration

import (
	"context"
	"fmt"
	"testing"
	"time"

	pb "filevault/proto/auth"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func authClient(t *testing.T) pb.AuthServiceClient {
	conn, err := grpc.NewClient("localhost:50051",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("failed to connect: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return pb.NewAuthServiceClient(conn)
}

func createTestUser(t *testing.T) string {
	t.Helper()
	client := authClient(t)
	ctx := context.Background()

	ts := time.Now().UnixNano()
	resp, err := client.Register(ctx, &pb.RegisterRequest{
		Username: fmt.Sprintf("test_user_%d", ts),
		Email:    fmt.Sprintf("test_user_%d@example.com", ts),
		Password: "testpass123",
	})
	if err != nil {
		t.Fatalf("failed to create integration user: %v", err)
	}
	if resp.UserId == "" {
		t.Fatal("expected created integration user id")
	}
	return resp.UserId
}

func TestAuthFlow(t *testing.T) {
	client := authClient(t)
	ctx := context.Background()

	email := fmt.Sprintf("integration_%d@test.com", time.Now().UnixNano())
	username := fmt.Sprintf("user_%d", time.Now().UnixNano())

	regResp, err := client.Register(ctx, &pb.RegisterRequest{
		Username: username,
		Email:    email,
		Password: "testpass123",
	})
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if regResp.UserId == "" {
		t.Fatal("expected user ID")
	}

	// Login
	loginResp, err := client.Login(ctx, &pb.LoginRequest{
		Email:    email,
		Password: "testpass123",
	})
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	if loginResp.AccessToken == "" {
		t.Fatal("expected access token")
	}

	// ValidateToken
	valResp, err := client.ValidateToken(ctx, &pb.ValidateRequest{
		Token: loginResp.AccessToken,
	})
	if err != nil {
		t.Fatalf("ValidateToken failed: %v", err)
	}
	if !valResp.Valid {
		t.Fatal("expected valid token")
	}
}
