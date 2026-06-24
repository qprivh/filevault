package main

import (
	"context"
	"database/sql"
	"fmt"

	pb "filevault/proto/audit"
)

type AuditStore interface {
	DB() *sql.DB
	InsertLog(ctx context.Context, userID, action string, resourceID, ipAddress *string, details string) (string, error)
	GetUserLogs(ctx context.Context, userID string, limit int32) ([]*pb.LogEntry, error)
	GetResourceLogs(ctx context.Context, resourceID string, limit int32) ([]*pb.LogEntry, error)
	QueryLogs(ctx context.Context, userID, action, resourceID string, limit int32) ([]*pb.LogEntry, error)
}

type postgresAuditStore struct {
	db *sql.DB
}

func newAuditStore(db *sql.DB) AuditStore {
	return &postgresAuditStore{db: db}
}

func (s *postgresAuditStore) DB() *sql.DB { return s.db }

func (s *postgresAuditStore) InsertLog(ctx context.Context, userID, action string, resourceID, ipAddress *string, details string) (string, error) {
	var logID string
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO audit_logs (user_id, action, resource_id, details, ip_address)
		 VALUES ($1, $2, $3, $4::jsonb, $5::inet) RETURNING id`,
		userID, action, resourceID, details, ipAddress,
	).Scan(&logID)
	return logID, err
}

func (s *postgresAuditStore) GetUserLogs(ctx context.Context, userID string, limit int32) ([]*pb.LogEntry, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, action, COALESCE(resource_id::text, ''),
		        COALESCE(details::text, '{}'), COALESCE(ip_address::text, ''), created_at
		 FROM audit_logs WHERE user_id = $1
		 ORDER BY created_at DESC LIMIT $2`,
		userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanLogs(rows), nil
}

func (s *postgresAuditStore) GetResourceLogs(ctx context.Context, resourceID string, limit int32) ([]*pb.LogEntry, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, COALESCE(user_id::text, ''), action, COALESCE(resource_id::text, ''),
		        COALESCE(details::text, '{}'), COALESCE(ip_address::text, ''), created_at
		 FROM audit_logs WHERE resource_id = $1
		 ORDER BY created_at DESC LIMIT $2`,
		resourceID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanLogs(rows), nil
}

func (s *postgresAuditStore) QueryLogs(ctx context.Context, userID, action, resourceID string, limit int32) ([]*pb.LogEntry, error) {
	query := `SELECT id, COALESCE(user_id::text, ''), action, COALESCE(resource_id::text, ''),
	           COALESCE(details::text, '{}'), COALESCE(ip_address::text, ''), created_at
	          FROM audit_logs WHERE 1=1`
	args := []interface{}{}
	idx := 1

	if userID != "" {
		query += fmt.Sprintf(" AND user_id = $%d", idx)
		args = append(args, userID)
		idx++
	}
	if action != "" {
		query += fmt.Sprintf(" AND action = $%d", idx)
		args = append(args, action)
		idx++
	}
	if resourceID != "" {
		query += fmt.Sprintf(" AND resource_id = $%d", idx)
		args = append(args, resourceID)
		idx++
	}
	query += fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d", idx)
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanLogs(rows), nil
}

func scanLogs(rows *sql.Rows) []*pb.LogEntry {
	var logs []*pb.LogEntry
	for rows.Next() {
		entry := &pb.LogEntry{}
		var createdAt interface{}
		err := rows.Scan(&entry.LogId, &entry.UserId, &entry.Action,
			&entry.ResourceId, &entry.Details, &entry.IpAddress, &createdAt)
		if err != nil {
			continue
		}
		if t, ok := createdAt.(interface{ String() string }); ok {
			entry.CreatedAt = t.String()
		}
		logs = append(logs, entry)
	}
	return logs
}
