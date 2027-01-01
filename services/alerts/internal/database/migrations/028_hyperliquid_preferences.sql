-- +goose Up
ALTER TABLE user_alert_preferences
    ADD COLUMN aggtrade_hyperliquid_futures boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_1m_hyperliquid_futures boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_5m_hyperliquid_futures boolean NOT NULL DEFAULT false;
