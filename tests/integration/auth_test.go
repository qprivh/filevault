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
