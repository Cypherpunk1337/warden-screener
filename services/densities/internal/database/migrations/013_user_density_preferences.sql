-- +goose Up
CREATE TABLE IF NOT EXISTS user_density_preferences (
    user_id                 UUID PRIMARY KEY,
    tg_enabled              BOOLEAN NOT NULL DEFAULT FALSE,
    base_tier_tg_enabled    BOOLEAN NOT NULL DEFAULT FALSE,
    tier_1_tg_enabled       BOOLEAN NOT NULL DEFAULT FALSE,
    tier_2_tg_enabled       BOOLEAN NOT NULL DEFAULT FALSE,
    approach_tg_enabled     BOOLEAN NOT NULL DEFAULT FALSE,
    erosion_tg_enabled      BOOLEAN NOT NULL DEFAULT FALSE,
    base_tier_visible       BOOLEAN NOT NULL DEFAULT TRUE,
    tier_1_visible          BOOLEAN NOT NULL DEFAULT TRUE,
    tier_2_visible          BOOLEAN NOT NULL DEFAULT TRUE,
    tier_1_multiplier       NUMERIC(10, 2) NOT NULL,
    tier_2_multiplier       NUMERIC(10, 2) NOT NULL,
    selected_exchanges      TEXT[] NOT NULL DEFAULT '{}',
    min_sizes               JSONB NOT NULL DEFAULT '{}'::jsonb,
    overrides               JSONB NOT NULL DEFAULT '[]'::jsonb,
    distance_limit_percent  NUMERIC(10, 2) NOT NULL,
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_user_density_prefs_active
    ON user_density_preferences (user_id) WHERE tg_enabled = TRUE;
