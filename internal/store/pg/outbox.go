package pg

import (
	"context"
	"encoding/json"

	"socl-x/internal/store"
)

func (s *Store) EnqueueOutbox(ctx context.Context, kind string, payload []byte, nowMs int64) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO archive_outbox (kind, payload, attempts, available_at, created_at)
		VALUES ($1, $2::jsonb, 0, $3, $3)`, kind, string(payload), nowMs)
	return err
}

func (s *Store) ClaimOutboxBatch(ctx context.Context, limit int, nowMs int64) ([]store.OutboxEntry, error) {
	if limit <= 0 {
		limit = 20
	}
	leaseUntil := nowMs + 30_000
	rows, err := s.pool.Query(ctx, `
		WITH due AS (
			SELECT id FROM archive_outbox
			WHERE available_at <= $1 AND attempts < 10
			ORDER BY available_at ASC, id ASC
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		UPDATE archive_outbox o
		SET available_at = $3
		FROM due
		WHERE o.id = due.id
		RETURNING o.id, o.kind, o.payload, o.attempts, o.available_at, o.created_at`,
		nowMs, limit, leaseUntil,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.OutboxEntry{}
	for rows.Next() {
		var e store.OutboxEntry
		var raw []byte
		if err := rows.Scan(&e.ID, &e.Kind, &raw, &e.Attempts, &e.AvailableAt, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Payload = json.RawMessage(raw)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CompleteOutbox(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM archive_outbox WHERE id = $1`, id)
	return err
}

func (s *Store) RetryOutbox(ctx context.Context, id int64, nextAvailableMs int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE archive_outbox
		SET attempts = attempts + 1, available_at = $1
		WHERE id = $2`, nextAvailableMs, id)
	return err
}
