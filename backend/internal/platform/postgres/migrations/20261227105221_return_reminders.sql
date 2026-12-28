-- +goose Up
ALTER TABLE borrow_requests ADD COLUMN IF NOT EXISTS active_at TIMESTAMPTZ;
ALTER TABLE borrow_requests ADD COLUMN IF NOT EXISTS return_reminder_sent_at TIMESTAMPTZ;

-- Requests that are already active: updated_at is the activation time, because
-- an active request only ever moves on to returned.
UPDATE borrow_requests SET active_at = updated_at
WHERE status = 'active' AND active_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_borrow_requests_reminder_due
  ON borrow_requests (active_at)
  WHERE status = 'active' AND return_reminder_sent_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_borrow_requests_reminder_due;
ALTER TABLE borrow_requests DROP COLUMN IF EXISTS return_reminder_sent_at;
ALTER TABLE borrow_requests DROP COLUMN IF EXISTS active_at;