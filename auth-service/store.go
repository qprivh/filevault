package main

import (
	"context"
	"database/sql"

	pb "filevault/proto/auth"
)

type AuthStore interface {
	DB() *sql.DB
	EmailExists(ctx context.Context, email string) (bool, error)
	InsertUser(ctx context.Context, username, email, passwordHash string) (string, error)
	GetUserByEmail(ctx context.Context, email string) (userID, passwordHash string, err error)
	SearchUsers(ctx context.Context, pattern string, limit int32) ([]*pb.UserInfo, error)
}

type postgresAuthStore struct {
	db *sql.DB
}

func newAuthStore(db *sql.DB) AuthStore {
	return &postgresAuthStore{db: db}
}

func (s *postgresAuthStore) DB() *sql.DB { return s.db }

func (s *postgresAuthStore) EmailExists(ctx context.Context, email string) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM users WHERE email=$1)", email,
	).Scan(&exists)
	return exists, err
}

func (s *postgresAuthStore) InsertUser(ctx context.Context, username, email, passwordHash string) (string, error) {
	var userID string
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO users (username, email, password_hash) VALUES ($1, $2, $3) RETURNING id`,
		username, email, passwordHash,
	).Scan(&userID)
	return userID, err
}

func (s *postgresAuthStore) GetUserByEmail(ctx context.Context, email string) (string, string, error) {
	var userID, passwordHash string
	err := s.db.QueryRowContext(ctx,
		"SELECT id, password_hash FROM users WHERE email=$1 AND is_active=true",
		email,
	).Scan(&userID, &passwordHash)
	return userID, passwordHash, err
}

func (s *postgresAuthStore) SearchUsers(ctx context.Context, pattern string, limit int32) ([]*pb.UserInfo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, username, email FROM users
		 WHERE username ILIKE $1 OR email ILIKE $1
		 ORDER BY username LIMIT $2`,
		pattern, limit,
	)
	if err != nil {
		return nil, err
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
	return users, nil
}
