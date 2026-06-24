// Package db provides shared PostgreSQL connection helpers for all microservices.
//
// Each service previously duplicated connectDB() and getEnv(); this package
// centralises that logic and ensures consistent pool settings across the fleet.
package db

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/lib/pq"
)

// Config holds PostgreSQL connection parameters, all with sensible defaults.
type Config struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
}

// DefaultConfig returns a Config populated from environment variables,
// falling back to the given defaults when a variable is unset.
func DefaultConfig() Config {
	return Config{
		Host:     GetEnv("DB_HOST", "localhost"),
		Port:     GetEnv("DB_PORT", "5432"),
		User:     GetEnv("DB_USER", "postgres"),
		Password: GetEnv("DB_PASSWORD", "postgres"),
		DBName:   GetEnv("DB_NAME", "filevault"),
	}
}

// Connect opens a connection to PostgreSQL, pings it, and configures the
// connection pool with production-suitable defaults.
func Connect(cfg Config) (*sql.DB, error) {
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.DBName,
	)

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping db: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)
	return db, nil
}

// MustConnect is like Connect but calls log.Fatalf on failure.
// Convenience for main() functions that cannot proceed without a database.
func MustConnect(cfg Config) *sql.DB {
	db, err := Connect(cfg)
	if err != nil {
		log.Fatalf("failed to connect to PostgreSQL: %v", err)
	}
	log.Println("connected to PostgreSQL")
	return db
}

// GetEnv reads an environment variable, returning the fallback if unset.
func GetEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
