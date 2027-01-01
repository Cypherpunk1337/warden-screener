-- +goose Up
ALTER TABLE custom_alerts DROP COLUMN IF EXISTS last_fired_at;

-- +goose Down
ALTER TABLE custom_alerts ADD COLUMN IF NOT EXISTS last_fired_at TIMESTAMPTZ;
