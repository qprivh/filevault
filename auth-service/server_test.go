package main

import (
	"context"
	"database/sql"
	"testing"
	"time"

	pb "filevault/proto/auth"

	"github.com/DATA-DOG/go-sqlmock"
	"golang.org/x/crypto/bcrypt"
)

func newAuthTestServer(db *sql.DB) *authServer {
	return &authServer{store: newAuthStore(db), db: db, jwtSecret: "test-secret"}
}

func newAuthTestServerNoDB() *authServer {
	return &authServer{jwtSecret: "test-secret"}
}

func TestRegister_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery("INSERT INTO users").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("test-uuid-1234"))

	server := newAuthTestServer(db)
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

	server := newAuthTestServer(db)
	_, err := server.Register(context.Background(), &pb.RegisterRequest{
		Username: "testuser",
		Email:    "existing@example.com",
		Password: "password123",
	})

	if err == nil {
		t.Error("expected error for duplicate email, got nil")
	}
}

func TestRegister_DBErrorOnCheck(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").WillReturnError(sql.ErrConnDone)

	server := newAuthTestServer(db)
	_, err := server.Register(context.Background(), &pb.RegisterRequest{
		Email: "u@test.com", Password: "pass",
	})
	if err == nil {
		t.Error("expected db error")
	}
}

func TestRegister_DBErrorOnInsert(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT EXISTS").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery("INSERT INTO users").WillReturnError(sql.ErrConnDone)

	server := newAuthTestServer(db)
	_, err := server.Register(context.Background(), &pb.RegisterRequest{
		Email: "u@test.com", Password: "pass",
	})
	if err == nil {
		t.Error("expected error on insert failure")
	}
}

func TestLogin_Success(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	mock.ExpectQuery("SELECT id, password_hash FROM users").
		WillReturnRows(sqlmock.NewRows([]string{"id", "password_hash"}).
			AddRow("user-uuid", string(hash)))

	server := newAuthTestServer(db)
	resp, err := server.Login(context.Background(), &pb.LoginRequest{
		Email:    "u@test.com",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if resp.AccessToken == "" {
		t.Error("expected access token")
	}
	if resp.RefreshToken == "" {
		t.Error("expected refresh token")
	}
	if resp.UserId != "user-uuid" {
		t.Error("wrong user id")
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	hash, _ := bcrypt.GenerateFromPassword([]byte("correct"), bcrypt.DefaultCost)
	mock.ExpectQuery("SELECT id, password_hash FROM users").
		WillReturnRows(sqlmock.NewRows([]string{"id", "password_hash"}).
			AddRow("user-uuid", string(hash)))

	server := newAuthTestServer(db)
	_, err := server.Login(context.Background(), &pb.LoginRequest{
		Email:    "u@test.com",
		Password: "wrong-password",
	})
	if err == nil {
		t.Error("expected error for wrong password")
	}
}

func TestLogin_UserNotFound(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT id, password_hash FROM users").
		WillReturnError(sql.ErrNoRows)

	server := newAuthTestServer(db)
	_, err := server.Login(context.Background(), &pb.LoginRequest{
		Email:    "nobody@test.com",
		Password: "pass",
	})
	if err == nil {
		t.Error("expected not found error")
	}
}

func TestValidateToken_Valid(t *testing.T) {
	server := newAuthTestServerNoDB()
	tok, err := server.generateToken("user-id-1", "u@test.com", 15*time.Minute)
	if err != nil {
		t.Fatalf("token generation failed: %v", err)
	}

	resp, err := server.ValidateToken(context.Background(), &pb.ValidateRequest{Token: tok})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Valid {
		t.Error("expected valid token")
	}
	if resp.UserId != "user-id-1" {
		t.Errorf("expected user-id-1, got %s", resp.UserId)
	}
	if resp.Email != "u@test.com" {
		t.Errorf("expected email, got %s", resp.Email)
	}
}

func TestValidateToken_Invalid(t *testing.T) {
	server := newAuthTestServerNoDB()
	resp, _ := server.ValidateToken(context.Background(), &pb.ValidateRequest{
		Token: "invalid.junk.token",
	})
	if resp.Valid {
		t.Error("expected invalid token")
	}
}

func TestValidateToken_EmptyToken(t *testing.T) {
	server := newAuthTestServerNoDB()
	resp, _ := server.ValidateToken(context.Background(), &pb.ValidateRequest{Token: ""})
	if resp.Valid {
		t.Error("expected invalid for empty token")
	}
}

func TestValidateToken_WrongSecret(t *testing.T) {
	signer := &authServer{jwtSecret: "secret-1"}
	tok, _ := signer.generateToken("user-id", "u@test.com", 15*time.Minute)

	verifier := &authServer{jwtSecret: "different-secret"}
	resp, _ := verifier.ValidateToken(context.Background(), &pb.ValidateRequest{Token: tok})
	if resp.Valid {
		t.Error("expected invalid token signed with different secret")
	}
}

func TestSearchUsers_ByEmail(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	rows := sqlmock.NewRows([]string{"id", "username", "email"}).
		AddRow("u1", "alice", "alice@test.com").
		AddRow("u2", "alex", "alex@test.com")

	mock.ExpectQuery("SELECT id, username, email FROM users").
		WithArgs("%ali%", int32(10)).
		WillReturnRows(rows)

	server := newAuthTestServer(db)
	resp, err := server.SearchUsers(context.Background(), &pb.SearchUsersRequest{
		Query: "ali",
		Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Users) != 2 {
		t.Errorf("expected 2, got %d", len(resp.Users))
	}
}

func TestSearchUsers_EmptyQuery(t *testing.T) {
	db, _, _ := sqlmock.New()
	defer db.Close()

	server := newAuthTestServer(db)
	_, err := server.SearchUsers(context.Background(), &pb.SearchUsersRequest{
		Query: "",
	})
	if err == nil {
		t.Error("expected error for empty query")
	}
}

func TestSearchUsers_DefaultLimit(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()

	mock.ExpectQuery("SELECT id, username, email FROM users").
		WithArgs("%test%", int32(10)). // default = 10
		WillReturnRows(sqlmock.NewRows([]string{"id", "username", "email"}))

	server := newAuthTestServer(db)
	_, err := server.SearchUsers(context.Background(), &pb.SearchUsersRequest{
		Query: "test",
		Limit: 0, // не задан
	})
	if err != nil {
		t.Fatal(err)
	}
}
