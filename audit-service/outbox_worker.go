package main

import (
	"context"
	"database/sql"
	"log"
	"time"
)

// OutboxWorker опрашивает audit_outbox раз в interval и переносит
// необработанные события в audit_logs. При успешном переносе помечает
// processed_at. Гарантия — at-least-once (event может прийти дважды
// если worker упал между INSERT в audit_logs и UPDATE outbox; решается
// идемпотентностью downstream при необходимости).
type OutboxWorker struct {
	db       *sql.DB
	interval time.Duration
	batch    int
}

func NewOutboxWorker(db *sql.DB) *OutboxWorker {
	return &OutboxWorker{
		db:       db,
		interval: 2 * time.Second,
		batch:    100,
	}
}

// Run — блокирующий метод, запускается в goroutine из main.
// Останавливается при отмене ctx.
func (w *OutboxWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	log.Printf("audit outbox worker started (interval=%s, batch=%d)", w.interval, w.batch)

	for {
		select {
		case <-ctx.Done():
			log.Printf("audit outbox worker stopped")
			return
		case <-ticker.C:
			n, err := w.processBatch(ctx)
			if err != nil {
				log.Printf("outbox batch failed: %v", err)
				continue
			}
			if n > 0 {
				log.Printf("outbox processed %d events", n)
			}
		}
	}
}

// processBatch — переносит до batch записей из outbox в audit_logs.
// Возвращает количество обработанных записей.
func (w *OutboxWorker) processBatch(ctx context.Context) (int, error) {
	rows, err := w.db.QueryContext(ctx,
		`SELECT id, user_id, action, resource_id, details
		 FROM audit_outbox
		 WHERE processed_at IS NULL
		 ORDER BY created_at ASC
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`,
		w.batch,
	)
	if err != nil {
		return 0, err
	}

	type evt struct {
		id, userID, action string
		resourceID         sql.NullString
		details            sql.NullString
	}
	var events []evt
	for rows.Next() {
		var e evt
		if err := rows.Scan(&e.id, &e.userID, &e.action, &e.resourceID, &e.details); err != nil {
			continue
		}
		events = append(events, e)
	}
	rows.Close()

	if len(events) == 0 {
		return 0, nil
	}

	for _, e := range events {
		tx, err := w.db.BeginTx(ctx, nil)
		if err != nil {
			log.Printf("outbox: begin tx failed for %s: %v", e.id, err)
			continue
		}

		var resourceID interface{}
		if e.resourceID.Valid {
			resourceID = e.resourceID.String
		}
		details := "{}"
		if e.details.Valid && e.details.String != "" {
			details = e.details.String
		}

		_, err = tx.ExecContext(ctx,
			`INSERT INTO audit_logs (user_id, action, resource_id, details)
			 VALUES ($1, $2, $3, $4::jsonb)`,
			e.userID, e.action, resourceID, details,
		)
		if err != nil {
			log.Printf("outbox: insert audit_log failed for %s: %v", e.id, err)
			tx.Rollback()
			continue
		}

		_, err = tx.ExecContext(ctx,
			`UPDATE audit_outbox SET processed_at = NOW() WHERE id = $1`,
			e.id,
		)
		if err != nil {
			log.Printf("outbox: mark processed failed for %s: %v", e.id, err)
			tx.Rollback()
			continue
		}

		if err := tx.Commit(); err != nil {
			log.Printf("outbox: commit failed for %s: %v", e.id, err)
		}
	}

	return len(events), nil
}
