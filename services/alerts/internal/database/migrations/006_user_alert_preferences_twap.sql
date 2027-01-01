-- +goose Up
ALTER TABLE user_alert_preferences
    ADD COLUMN IF NOT EXISTS twap_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS twap_min_ntl_usd BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS twap_tg_enabled BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_user_alert_prefs_twap_tg_active
    ON user_alert_preferences (twap_min_ntl_usd) WHERE twap_tg_enabled = TRUE;

-- +goose Down
DROP INDEX IF EXISTS idx_user_alert_prefs_twap_tg_active;
ALTER TABLE user_alert_preferences
    DROP COLUMN IF EXISTS twap_tg_enabled,
    DROP COLUMN IF EXISTS twap_min_ntl_usd,
    DROP COLUMN IF EXISTS twap_enabled;
