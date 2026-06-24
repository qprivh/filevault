// Package audit provides a shared client for writing events to audit_outbox.
//
// Events are written to the outbox in the same transaction as the operation
// that produced them. A worker in audit-service polls the outbox and transfers
// rows to audit_logs, guaranteeing at-least-once delivery: if the tx rolls
// back, the event rolls back with it; if the commit succeeds, the event is
// guaranteed to reach the log.
package audit

import (
	"context"
	"database/sql"
	"log"
)

// Client writes audit events to the audit_outbox table.
// Safe to use as a singleton — all methods are stateless.
type Client struct{}

// NewClient returns a new audit Client.
func NewClient() *Client {
	return &Client{}
}

// LogTx inserts an event into the outbox through the given transaction.
// Use this inside any mutating operation that already has a tx open, so the
// audit row is atomic with the business write.
func (c *Client) LogTx(ctx context.Context, tx *sql.Tx, userID, action, resourceID, details string) {
	if c == nil || tx == nil {
		return
	}
	insertOutbox(func(args ...interface{}) error {
		_, err := tx.ExecContext(ctx, outboxInsertSQL, args...)
		return err
	}, userID, action, resourceID, details, "(tx)")
}

// Log inserts an event into the outbox without a transaction.
// Use for read-only operations (downloads, logins) where there is no tx.
func (c *Client) Log(ctx context.Context, db *sql.DB, userID, action, resourceID, details string) {
	if c == nil || db == nil {
		return
	}
	insertOutbox(func(args ...interface{}) error {
		_, err := db.ExecContext(ctx, outboxInsertSQL, args...)
		return err
	}, userID, action, resourceID, details, "")
}

const outboxInsertSQL = `INSERT INTO audit_outbox (user_id, action, resource_id, details)
                         VALUES ($1, $2, $3, $4::jsonb)`

func insertOutbox(exec func(...interface{}) error, userID, action, resourceID, details, tag string) {
	var resID interface{}
	if resourceID != "" {
		resID = resourceID
	}
	if details == "" {
		details = "{}"
	}
	if err := exec(userID, action, resID, details); err != nil {
		if tag != "" {
			log.Printf("audit outbox insert %s failed: %v", tag, err)
		} else {
			log.Printf("audit outbox insert failed: %v", err)
		}
	}
}
