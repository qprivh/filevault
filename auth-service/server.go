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
	db        *sql.DB
	jwtSecret string
	audit     *audit.Client
}

// Register — регистрация нового пользователя
func (s *authServer) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {

	// Проверяем что email не занят
	var exists bool
	err := s.db.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM users WHERE email=$1)", req.Email,
	).Scan(&exists)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	if exists {
		return nil, status.Error(codes.AlreadyExists, "email already registered")
	}

	// Хэшируем пароль через bcrypt
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to hash password")
	}

	// Сохраняем пользователя
	var userID string
	err = s.db.QueryRowContext(ctx,
		`INSERT INTO users (username, email, password_hash)
		VALUES ($1, $2, $3) RETURNING id`,
		req.Username, req.Email, string(hash),
	).Scan(&userID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create user: %v", err)
	}

	s.audit.Log(ctx, s.db, userID, "register", userID, `{"email":"`+req.Email+`"}`)

	return &pb.RegisterResponse{
		UserId:  userID,
		Message: "user registered successfully",
	}, nil
}

// Login — вход и выдача JWT токена
func (s *authServer) Login(ctx context.Context, req *pb.LoginRequest) (*pb.LoginResponse, error) {

	// Ищем пользователя по email
	var userID, passwordHash string
	err := s.db.QueryRowContext(ctx,
		"SELECT id, password_hash FROM users WHERE email=$1 AND is_active=true",
		req.Email,
	).Scan(&userID, &passwordHash)
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.NotFound, "invalid email or password")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}

	// Проверяем пароль
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		return nil, status.Error(codes.Unauthenticated, "invalid email or password")
	}

	// Генерируем access token (15 минут)
	accessToken, err := s.generateToken(userID, req.Email, 15*time.Minute)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to generate token")
	}

	// Генерируем refresh token (7 дней)
	refreshToken, err := s.generateToken(userID, req.Email, 7*24*time.Hour)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to generate refresh token")
	}

	s.audit.Log(ctx, s.db, userID, "login", userID, `{"email":"`+req.Email+`"}`)

	return &pb.LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		UserId:       userID,
	}, nil
}

// ValidateToken — проверка JWT токена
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
		Valid:  true,
		UserId: claims["user_id"].(string),
		Email:  claims["email"].(string),
	}, nil
}

// generateToken — вспомогательная функция создания JWT
func (s *authServer) generateToken(userID, email string, duration time.Duration) (string, error) {
	claims := jwt.MapClaims{
		"user_id": userID,
		"email":   email,
		"exp":     time.Now().Add(duration).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.jwtSecret))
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

	rows, err := s.db.QueryContext(ctx,
		`SELECT id, username, email FROM users
		 WHERE username ILIKE $1 OR email ILIKE $1
		 ORDER BY username
		 LIMIT $2`,
		pattern, limit,
	)
	if err != nil {
		return nil, status.Error(codes.Internal, "db error")
	}
	defer rows.Close()

	var users []*pb.UserInfo
	for rows.Next() {
		u := &pb.UserInfo{}
		if err := rows.Scan(&u.Id, &u.Username, &u.Email); err != nil {
			continue
		}
		users = append(users, u)
	}

	return &pb.SearchUsersResponse{Users: users}, nil
}
