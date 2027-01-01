-- +goose Up
ALTER TABLE user_alert_preferences
    ADD COLUMN IF NOT EXISTS aggtrade_min_percent DOUBLE PRECISION NOT NULL DEFAULT 1;

-- +goose Down
ALTER TABLE user_alert_preferences
    DROP COLUMN IF EXISTS aggtrade_min_percent;
