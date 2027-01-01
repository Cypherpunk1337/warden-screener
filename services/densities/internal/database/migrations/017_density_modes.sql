-- +goose Up
ALTER TABLE user_density_preferences RENAME TO user_density_settings_legacy;
ALTER INDEX IF EXISTS idx_user_density_prefs_active RENAME TO idx_user_density_settings_legacy_active;

ALTER TABLE user_density_settings_legacy
    ADD COLUMN IF NOT EXISTS colors JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS densities_per_side INTEGER NOT NULL DEFAULT 5;

CREATE TABLE IF NOT EXISTS user_density_settings_v2 (
    user_id                 UUID PRIMARY KEY,
    tg_enabled              BOOLEAN NOT NULL DEFAULT FALSE,
    small_tg_enabled        BOOLEAN NOT NULL DEFAULT FALSE,
    medium_tg_enabled       BOOLEAN NOT NULL DEFAULT FALSE,
    large_tg_enabled        BOOLEAN NOT NULL DEFAULT FALSE,
    approach_tg_enabled     BOOLEAN NOT NULL DEFAULT FALSE,
    erosion_tg_enabled      BOOLEAN NOT NULL DEFAULT FALSE,
    small_visible           BOOLEAN NOT NULL DEFAULT TRUE,
    medium_visible          BOOLEAN NOT NULL DEFAULT TRUE,
    large_visible           BOOLEAN NOT NULL DEFAULT TRUE,
    selected_exchanges      TEXT[] NOT NULL DEFAULT '{}',
    hidden_assets           TEXT[] NOT NULL DEFAULT '{}',
    distance_limit_percent  NUMERIC(10, 2) NOT NULL,
    min_lifetime_seconds    INTEGER NOT NULL,
    colors                  JSONB NOT NULL DEFAULT '{}'::jsonb,
    densities_per_side      INTEGER NOT NULL DEFAULT 5,
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO user_density_settings_v2 (
    user_id, tg_enabled,
    small_tg_enabled, medium_tg_enabled, large_tg_enabled,
    approach_tg_enabled, erosion_tg_enabled,
    small_visible, medium_visible, large_visible,
    selected_exchanges, hidden_assets, distance_limit_percent, min_lifetime_seconds
)
SELECT
    user_id, tg_enabled,
    base_tier_tg_enabled, tier_1_tg_enabled, tier_2_tg_enabled,
    approach_tg_enabled, erosion_tg_enabled,
    base_tier_visible, tier_1_visible, tier_2_visible,
    selected_exchanges, hidden_assets, distance_limit_percent, min_lifetime_seconds
FROM user_density_settings_legacy
ON CONFLICT (user_id) DO NOTHING;

UPDATE user_density_settings_legacy SET min_lifetime_seconds = 300;
UPDATE user_density_settings_legacy SET tier_1_multiplier = 5 WHERE tier_1_multiplier <= 0;
UPDATE user_density_settings_legacy SET tier_2_multiplier = 10 WHERE tier_2_multiplier <= 0;

CREATE TABLE IF NOT EXISTS user_density_mode (
    user_id     UUID PRIMARY KEY,
    mode        TEXT NOT NULL CHECK (mode IN ('legacy', 'v2')),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
