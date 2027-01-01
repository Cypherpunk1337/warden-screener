-- +goose Up
CREATE TABLE IF NOT EXISTS user_alert_preferences (
    user_id    UUID PRIMARY KEY,
    tg_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS user_alert_preferences;
