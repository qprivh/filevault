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
	"strconv"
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

// MustConnect is like Connect but retries during startup before calling
// log.Fatalf. Containers can start while Docker DNS or Postgres is still
// settling; a single failed ping should not crash the service immediately.
func MustConnect(cfg Config) *sql.DB {
	db, err := connectWithRetry(cfg, Connect, connectAttempts(), connectRetryDelay())
	if err != nil {
		log.Fatalf("failed to connect to PostgreSQL: %v", err)
	}
	log.Println("connected to PostgreSQL")
	return db
}

func connectWithRetry(cfg Config, connect func(Config) (*sql.DB, error), attempts int, delay time.Duration) (*sql.DB, error) {
	if attempts < 1 {
		attempts = 1
	}

	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		db, err := connect(cfg)
		if err == nil {
			return db, nil
		}
		lastErr = err
		if attempt < attempts {
			log.Printf("failed to connect to PostgreSQL (attempt %d/%d): %v; retrying in %s",
				attempt, attempts, err, delay)
			time.Sleep(delay)
		}
	}
	return nil, lastErr
}

func connectAttempts() int {
	const fallback = 30
	raw := os.Getenv("DB_CONNECT_ATTEMPTS")
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return fallback
	}
	return n
}

func connectRetryDelay() time.Duration {
	const fallback = time.Second
	raw := os.Getenv("DB_CONNECT_RETRY_DELAY")
	if raw == "" {
		return fallback
	}
	delay, err := time.ParseDuration(raw)
	if err != nil || delay < 0 {
		return fallback
	}
	return delay
}

// GetEnv reads an environment variable, returning the fallback if unset.
func GetEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
