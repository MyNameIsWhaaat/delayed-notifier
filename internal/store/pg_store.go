package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/MyNameIsWhaaat/delayed-notifier/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")

type PGStore struct {
	pool *pgxpool.Pool
}

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

type CreateParams struct {
	Channel   string          `json:"channel"`
	Recipient string          `json:"recipient"`
	Payload   json.RawMessage `json:"payload"`
	SendAt    time.Time       `json:"send_at"`
}

func (s *PGStore) Create(ctx context.Context, p CreateParams) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO notifications (status, channel, recipient, payload, send_at, next_attempt_at)
		VALUES ($1, $2, $3, $4, $5, $5)
		RETURNING id::text
	`, domain.StatusScheduled, p.Channel, p.Recipient, []byte(p.Payload), p.SendAt).Scan(&id)
	return id, err
}

func (s *PGStore) Get(ctx context.Context, id string) (domain.Notification, error) {
	var n domain.Notification
	var lastErr *string
	var sentAt, canceledAt *time.Time

	err := s.pool.QueryRow(ctx, `
		SELECT id::text, status, channel, recipient, payload, send_at, next_attempt_at,
		       attempts, last_error, created_at, updated_at, sent_at, canceled_at
		FROM notifications
		WHERE id = $1
	`, id).Scan(
		&n.ID, &n.Status, &n.Channel, &n.Recipient, &n.Payload, &n.SendAt, &n.NextAttemptAt,
		&n.Attempts, &lastErr, &n.CreatedAt, &n.UpdatedAt, &sentAt, &canceledAt,
	)
	if err != nil {
		return domain.Notification{}, ErrNotFound
	}
	n.LastError = lastErr
	n.SentAt = sentAt
	n.CanceledAt = canceledAt
	return n, nil
}

func (s *PGStore) Cancel(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE notifications
		SET status = 'canceled',
		    canceled_at = now(),
		    updated_at = now()
		WHERE id = $1 AND status IN ('scheduled','processing')
	`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		return nil
	}

	_, err = s.Get(ctx, id)
	if err != nil {
		return ErrNotFound
	}

	return nil
}

func (s *PGStore) PickDueIDs(ctx context.Context, limit int) ([]string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		WITH picked AS (
			SELECT id
			FROM notifications
			WHERE status = 'scheduled' AND next_attempt_at <= now()
			ORDER BY next_attempt_at
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		UPDATE notifications n
		SET status = 'processing',
		    processing_until = now() + interval '30 seconds',
		    updated_at = now()
		FROM picked
		WHERE n.id = picked.id
		RETURNING n.id::text
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return ids, nil
}

func (s *PGStore) BackToScheduled(ctx context.Context, id string, lastErr string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE notifications
		SET status='scheduled',
		    next_attempt_at = now() + interval '5 seconds',
		    last_error = $2,
		    updated_at = now()
		WHERE id=$1
	`, id, lastErr)
	return err
}

func (s *PGStore) MarkSent(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE notifications
		SET status='sent', sent_at=now(), updated_at=now(), processing_until=NULL
		WHERE id=$1 AND status='processing' AND canceled_at IS NULL
	`, id)
	return err
}

func (s *PGStore) ScheduleRetry(ctx context.Context, id string, attempts int, nextAttemptAt time.Time, lastErr string, maxAttempts int) error {
	if attempts >= maxAttempts {
		_, err := s.pool.Exec(ctx, `
			UPDATE notifications
			SET status = 'failed', attempts = $2, last_error = $3, updated_at = now()
			WHERE id = $1
		`, id, attempts, lastErr)
		return err
	}

	_, err := s.pool.Exec(ctx, `
		UPDATE notifications
		SET status = 'scheduled',
		    attempts = $2,
		    next_attempt_at = $3,
		    last_error = $4,
		    updated_at = now()
		WHERE id = $1
	`, id, attempts, nextAttemptAt, lastErr)
	return err
}

func (s *PGStore) RequeueExpiredProcessing(ctx context.Context, limit int) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		WITH stuck AS (
			SELECT id
			FROM notifications
			WHERE status='processing'
			  AND processing_until IS NOT NULL
			  AND processing_until <= now()
			ORDER BY processing_until
			LIMIT $1
		)
		UPDATE notifications n
		SET status='scheduled',
		    next_attempt_at = now() + interval '30 seconds',
		    processing_until = NULL,
		    updated_at = now()
		FROM stuck
		WHERE n.id = stuck.id
	`, limit)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s *PGStore) ListRecent(ctx context.Context, limit int) ([]domain.Notification, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id::text, status, channel, recipient, payload, send_at, next_attempt_at,
		       attempts, last_error, created_at, updated_at, sent_at, canceled_at, processing_until
		FROM notifications
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Notification
	for rows.Next() {
		var n domain.Notification
		var lastErr *string
		var sentAt, canceledAt, processingUntil *time.Time

		if err := rows.Scan(
			&n.ID, &n.Status, &n.Channel, &n.Recipient, &n.Payload, &n.SendAt, &n.NextAttemptAt,
			&n.Attempts, &lastErr, &n.CreatedAt, &n.UpdatedAt, &sentAt, &canceledAt, &processingUntil,
		); err != nil {
			return nil, err
		}
		n.LastError = lastErr
		n.SentAt = sentAt
		n.CanceledAt = canceledAt
		n.ProcessingUntil = processingUntil
		out = append(out, n)
	}
	return out, rows.Err()
}
