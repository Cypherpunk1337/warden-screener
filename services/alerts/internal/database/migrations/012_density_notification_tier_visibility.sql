-- +goose Up
ALTER TABLE user_density_notification_settings
    ADD COLUMN IF NOT EXISTS base_tier_visible BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS tier_1_visible    BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS tier_2_visible    BOOLEAN NOT NULL DEFAULT TRUE;

-- +goose Down
ALTER TABLE user_density_notification_settings
    DROP COLUMN IF EXISTS base_tier_visible,
    DROP COLUMN IF EXISTS tier_1_visible,
    DROP COLUMN IF EXISTS tier_2_visible;
