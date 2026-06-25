package db

import (
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestConnectWithRetryRetriesUntilSuccess(t *testing.T) {
	attempts := 0
	db, err := connectWithRetry(Config{}, func(Config) (*sql.DB, error) {
		attempts++
		if attempts < 3 {
			return nil, errors.New("temporary db failure")
		}
		return nil, nil
	}, 5, 0)

	if err != nil {
		t.Fatalf("expected success after retry, got %v", err)
	}
	if db != nil {
		t.Fatalf("expected nil test db handle, got %v", db)
	}
	if attempts != 3 {
		t.Fatalf("expected 3 attempts, got %d", attempts)
	}
}

func TestConnectWithRetryReturnsLastError(t *testing.T) {
	firstErr := errors.New("first")
	lastErr := errors.New("last")
	errs := []error{firstErr, lastErr}
	attempts := 0

	_, err := connectWithRetry(Config{}, func(Config) (*sql.DB, error) {
		err := errs[attempts]
		attempts++
		return nil, err
	}, 2, 0)

	if !errors.Is(err, lastErr) {
		t.Fatalf("expected last error %v, got %v", lastErr, err)
	}
	if attempts != 2 {
		t.Fatalf("expected 2 attempts, got %d", attempts)
	}
}

func TestConnectWithRetryTreatsInvalidAttemptsAsOne(t *testing.T) {
	attempts := 0
	_, err := connectWithRetry(Config{}, func(Config) (*sql.DB, error) {
		attempts++
		return nil, errors.New("db failure")
	}, 0, time.Millisecond)

	if err == nil {
		t.Fatal("expected error")
	}
	if attempts != 1 {
		t.Fatalf("expected 1 attempt, got %d", attempts)
	}
}
