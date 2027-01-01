-- +goose Up
ALTER TABLE custom_alerts
    ADD COLUMN IF NOT EXISTS open_tigertrade BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS open_vataga BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS tigertrade_link_group TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE custom_alerts
    DROP COLUMN IF EXISTS open_tigertrade,
    DROP COLUMN IF EXISTS open_vataga,
    DROP COLUMN IF EXISTS tigertrade_link_group;
