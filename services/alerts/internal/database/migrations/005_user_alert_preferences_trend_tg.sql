-- +goose Up
ALTER TABLE user_alert_preferences
    ADD COLUMN IF NOT EXISTS trend_tg_enabled BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE user_alert_preferences DROP COLUMN IF EXISTS trend_tg_enabled;
