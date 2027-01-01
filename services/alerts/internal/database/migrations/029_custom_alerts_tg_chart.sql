-- +goose Up
ALTER TABLE custom_alerts
    ADD COLUMN IF NOT EXISTS tg_chart_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS tg_chart_interval TEXT NOT NULL DEFAULT '1m';

-- +goose Down
ALTER TABLE custom_alerts
    DROP COLUMN IF EXISTS tg_chart_interval,
    DROP COLUMN IF EXISTS tg_chart_enabled;
