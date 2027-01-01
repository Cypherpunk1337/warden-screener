-- +goose Up
ALTER TABLE custom_alerts
    ADD COLUMN IF NOT EXISTS sound_id TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE custom_alerts
    DROP COLUMN IF EXISTS sound_id;
