package main

import (
	"context"
	"database/sql"
	"filevault/internal/audit"
	"strings"
	"time"

	pb "filevault/proto/auth"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type authServer struct {
	pb.UnimplementedAuthServiceServer
	store     AuthStore
	db        *sql.DB // kept for test compatibility
	jwtSecret string
	audit     *audit.Client
}

func (s *authServer) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	exists, err := s.store.EmailExists(ctx, req.Email)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if exists {
		return nil, status.Error(codes.AlreadyExists, "email already registered")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to hash password")
	}

	userID, err := s.store.InsertUser(ctx, req.Username, req.Email, string(hash))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create user: %v", err)
	}

	s.audit.Log(ctx, s.store.DB(), userID, "register", userID, `{"email":"`+req.Email+`"}`)

	return &pb.RegisterResponse{UserId: userID, Message: "user registered successfully"}, nil
}

func (s *authServer) Login(ctx context.Context, req *pb.LoginRequest) (*pb.LoginResponse, error) {
	userID, passwordHash, err := s.store.GetUserByEmail(ctx, req.Email)
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "invalid email or password")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		return nil, status.Error(codes.Unauthenticated, "invalid email or password")
	}

	accessToken, err := s.generateToken(userID, req.Email, 15*time.Minute)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to generate token")
	}

	refreshToken, err := s.generateToken(userID, req.Email, 7*24*time.Hour)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to generate refresh token")
	}

	s.audit.Log(ctx, s.store.DB(), userID, "login", userID, `{"email":"`+req.Email+`"}`)

	return &pb.LoginResponse{
		AccessToken: accessToken, RefreshToken: refreshToken, UserId: userID,
	}, nil
}

func (s *authServer) ValidateToken(ctx context.Context, req *pb.ValidateRequest) (*pb.ValidateResponse, error) {
	token, err := jwt.Parse(req.Token, func(t *jwt.Token) (interface{}, error) {
		return []byte(s.jwtSecret), nil
	})
	if err != nil || !token.Valid {
		return &pb.ValidateResponse{Valid: false}, nil
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return &pb.ValidateResponse{Valid: false}, nil
	}

	return &pb.ValidateResponse{
		Valid: true, UserId: claims["user_id"].(string), Email: claims["email"].(string),
	}, nil
}

func (s *authServer) SearchUsers(ctx context.Context, req *pb.SearchUsersRequest) (*pb.SearchUsersResponse, error) {
	q := strings.TrimSpace(req.Query)
	if q == "" {
		return nil, status.Error(codes.InvalidArgument, "query required")
	}

	limit := req.Limit
	if limit <= 0 || limit > 50 {
		limit = 10
	}

	pattern := "%" + q + "%"

	users, err := s.store.SearchUsers(ctx, pattern, limit)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}

	return &pb.SearchUsersResponse{Users: users}, nil
}

func (s *authServer) generateToken(userID, email string, duration time.Duration) (string, error) {
	claims := jwt.MapClaims{
		"user_id": userID,
		"email":   email,
		"exp":     time.Now().Add(duration).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.jwtSecret))
}
