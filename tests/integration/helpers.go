package integration

import (
	"context"
	"fmt"
	"testing"
	"time"

	authpb "filevault/proto/auth"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// testUser — регистрирует случайного пользователя и возвращает его UUID.
// Используется как helper во всех integration тестах.
func testUser(t *testing.T) string {
	t.Helper()

	conn, err := grpc.NewClient("localhost:50051",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("failed to connect to auth-service: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	client := authpb.NewAuthServiceClient(conn)

	// Уникальный email и username чтобы не было коллизий между тестами
	suffix := fmt.Sprintf("%d_%d", time.Now().UnixNano(), len(t.Name()))
	email := fmt.Sprintf("test_%s@test.com", suffix)
	username := fmt.Sprintf("test_%s", suffix)

	resp, err := client.Register(context.Background(), &authpb.RegisterRequest{
		Username: username,
		Email:    email,
		Password: "pass123",
	})
	if err != nil {
		t.Fatalf("failed to register test user: %v", err)
	}
	return resp.UserId
}
