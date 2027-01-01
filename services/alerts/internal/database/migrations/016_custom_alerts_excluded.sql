-- +goose Up
ALTER TABLE custom_alerts
    ADD COLUMN IF NOT EXISTS excluded_base_assets TEXT[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE custom_alerts
    DROP COLUMN IF EXISTS excluded_base_assets;
