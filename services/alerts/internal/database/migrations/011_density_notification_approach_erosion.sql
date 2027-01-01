-- +goose Up
ALTER TABLE user_density_notification_settings
    ADD COLUMN IF NOT EXISTS approach_tg_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS erosion_tg_enabled  BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE user_density_notification_settings
    DROP COLUMN IF EXISTS approach_tg_enabled,
    DROP COLUMN IF EXISTS erosion_tg_enabled;
