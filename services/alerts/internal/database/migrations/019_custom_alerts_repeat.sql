-- +goose Up
ALTER TABLE custom_alerts
    ADD COLUMN IF NOT EXISTS repeat_while_active BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE custom_alerts
    DROP COLUMN IF EXISTS repeat_while_active;
