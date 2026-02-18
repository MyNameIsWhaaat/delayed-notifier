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
		SET status = $2, canceled_at = now(), updated_at = now()
		WHERE id = $1 AND status IN ('scheduled','processing')
	`, id, domain.StatusCanceled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}