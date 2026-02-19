DROP INDEX IF EXISTS notifications_processing_until_idx;
ALTER TABLE notifications DROP COLUMN IF EXISTS processing_until;