-- +goose Up
ALTER TABLE user_alert_preferences
    ADD COLUMN IF NOT EXISTS uptick_tg_enabled BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_user_alert_prefs_uptick_tg_active
    ON user_alert_preferences (user_id) WHERE uptick_tg_enabled = TRUE;

-- +goose Down
DROP INDEX IF EXISTS idx_user_alert_prefs_uptick_tg_active;
ALTER TABLE user_alert_preferences
    DROP COLUMN IF EXISTS uptick_tg_enabled;
