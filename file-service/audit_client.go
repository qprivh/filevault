package main

import (
	"context"
	"database/sql"
	"log"
)

// AuditClient теперь пишет события в audit_outbox в той же транзакции,
// что и основная операция. Гарантирует at-least-once delivery:
// если tx откатилась — событие не появится; если commit прошёл —
// событие гарантированно попадёт в очередь, и worker в audit-service
// его обработает.
type AuditClient struct{}

func newAuditClient(addr string) *AuditClient {
	// Параметр addr больше не нужен, но оставлен для совместимости с main.go.
	// Раньше здесь открывалось gRPC соединение.
	_ = addr
	return &AuditClient{}
}

// LogTx — записывает событие в outbox через переданную транзакцию.
// Используется внутри транзакционных операций (Upload, etc.)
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
	_, err := tx.ExecContext(ctx,
		`INSERT INTO audit_outbox (user_id, action, resource_id, details)
		 VALUES ($1, $2, $3, $4::jsonb)`,
		userID, action, resID, details,
	)
	if err != nil {
		// Не фейлим основную операцию — но логируем.
		// Если tx позже откатится по другой причине, эта вставка тоже откатится.
		log.Printf("audit outbox insert failed: %v", err)
	}
}

// Log — для случаев когда транзакции нет (read-only операции).
// Использует переданный db напрямую — не транзакционно.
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
	_, err := db.ExecContext(ctx,
		`INSERT INTO audit_outbox (user_id, action, resource_id, details)
		 VALUES ($1, $2, $3, $4::jsonb)`,
		userID, action, resID, details,
	)
	if err != nil {
		log.Printf("audit outbox insert failed: %v", err)
	}
}
