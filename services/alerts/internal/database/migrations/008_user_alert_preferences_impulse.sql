-- +goose Up
ALTER TABLE user_alert_preferences
    ADD COLUMN IF NOT EXISTS aggtrade_tg_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS aggtrade_binance_futures BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS aggtrade_bybit_linear BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS aggtrade_okx_swap BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS aggtrade_min_volume_usd BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS aggtrade_assets TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS kline_1m_tg_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS kline_1m_binance_futures BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS kline_1m_bybit_linear BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS kline_1m_okx_swap BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS kline_5m_tg_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS kline_5m_binance_futures BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS kline_5m_bybit_linear BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS kline_5m_okx_swap BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS idx_user_alert_prefs_aggtrade_tg_active
    ON user_alert_preferences (aggtrade_min_volume_usd) WHERE aggtrade_tg_enabled = TRUE;

CREATE INDEX IF NOT EXISTS idx_user_alert_prefs_kline_1m_tg_active
    ON user_alert_preferences (user_id) WHERE kline_1m_tg_enabled = TRUE;

CREATE INDEX IF NOT EXISTS idx_user_alert_prefs_kline_5m_tg_active
    ON user_alert_preferences (user_id) WHERE kline_5m_tg_enabled = TRUE;

-- +goose Down
DROP INDEX IF EXISTS idx_user_alert_prefs_kline_5m_tg_active;
DROP INDEX IF EXISTS idx_user_alert_prefs_kline_1m_tg_active;
DROP INDEX IF EXISTS idx_user_alert_prefs_aggtrade_tg_active;

ALTER TABLE user_alert_preferences
    DROP COLUMN IF EXISTS kline_5m_okx_swap,
    DROP COLUMN IF EXISTS kline_5m_bybit_linear,
    DROP COLUMN IF EXISTS kline_5m_binance_futures,
    DROP COLUMN IF EXISTS kline_5m_tg_enabled,
    DROP COLUMN IF EXISTS kline_1m_okx_swap,
    DROP COLUMN IF EXISTS kline_1m_bybit_linear,
    DROP COLUMN IF EXISTS kline_1m_binance_futures,
    DROP COLUMN IF EXISTS kline_1m_tg_enabled,
    DROP COLUMN IF EXISTS aggtrade_assets,
    DROP COLUMN IF EXISTS aggtrade_min_volume_usd,
    DROP COLUMN IF EXISTS aggtrade_okx_swap,
    DROP COLUMN IF EXISTS aggtrade_bybit_linear,
    DROP COLUMN IF EXISTS aggtrade_binance_futures,
    DROP COLUMN IF EXISTS aggtrade_tg_enabled;
