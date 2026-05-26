package main

import (
	"context"
	"testing"

	pb "filevault/proto/auth"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestRegister_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	mock.ExpectQuery("INSERT INTO users").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).
			AddRow("test-uuid-1234"))

	server := &authServer{db: db, jwtSecret: "test-secret"}
	resp, err := server.Register(context.Background(), &pb.RegisterRequest{
		Username: "testuser",
		Email:    "test@example.com",
		Password: "password123",
	})

	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
	if resp.UserId != "test-uuid-1234" {
		t.Errorf("expected user id, got: %s", resp.UserId)
	}
}

func TestRegister_DuplicateEmail(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	server := &authServer{db: db, jwtSecret: "test-secret"}
	_, err := server.Register(context.Background(), &pb.RegisterRequest{
		Username: "testuser",
		Email:    "existing@example.com",
		Password: "password123",
	})

	if err == nil {
		t.Error("expected error for duplicate email, got nil")
	}
}
