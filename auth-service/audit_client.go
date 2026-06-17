package main

import (
	"context"
	"database/sql"
	"log"
)

// AuditClient теперь пишет события в audit_outbox через общую БД.
// Worker в audit-service переносит их в audit_logs.
type AuditClient struct{}

func newAuditClient(addr string) *AuditClient {
	_ = addr // больше не нужен, оставлен для совместимости с main.go
	return &AuditClient{}
}

// LogTx — для записей внутри транзакции (event атомарен с операцией).
func (a *AuditClient) LogTx(ctx context.Context, tx *sql.Tx, userID, action, resourceID, details string) {
	if a == nil || tx == nil {
		return
	}
	var resID interface{}
	if resourceID != "" {
		resID = resourceID
	}
	if details == "" {
		details = "{}"
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO audit_outbox (user_id, action, resource_id, details)
		 VALUES ($1, $2, $3, $4::jsonb)`,
		userID, action, resID, details,
	); err != nil {
		log.Printf("audit outbox insert (tx) failed: %v", err)
	}
}

// Log — non-transactional INSERT в outbox.
func (a *AuditClient) Log(ctx context.Context, db *sql.DB, userID, action, resourceID, details string) {
	if a == nil || db == nil {
		return
	}
	var resID interface{}
	if resourceID != "" {
		resID = resourceID
	}
	if details == "" {
		details = "{}"
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO audit_outbox (user_id, action, resource_id, details)
		 VALUES ($1, $2, $3, $4::jsonb)`,
		userID, action, resID, details,
	); err != nil {
		log.Printf("audit outbox insert failed: %v", err)
	}
}
