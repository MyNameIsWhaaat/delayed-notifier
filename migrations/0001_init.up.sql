CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS notifications (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),

  status text NOT NULL,
  channel text NOT NULL,
  recipient text NOT NULL,
  payload jsonb NOT NULL,

  send_at timestamptz NOT NULL,
  next_attempt_at timestamptz NOT NULL,

  attempts int NOT NULL DEFAULT 0,
  last_error text,

  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),

  sent_at timestamptz,
  canceled_at timestamptz
);

CREATE INDEX IF NOT EXISTS notifications_due_idx
  ON notifications (status, next_attempt_at);