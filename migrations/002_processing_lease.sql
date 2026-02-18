ALTER TABLE notifications
ADD COLUMN IF NOT EXISTS processing_until timestamptz;

CREATE INDEX IF NOT EXISTS notifications_processing_until_idx
ON notifications (status, processing_until);