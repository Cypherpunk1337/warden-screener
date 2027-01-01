-- +goose Up
ALTER TABLE user_alert_preferences
    ADD COLUMN aggtrade_bitget_futures boolean NOT NULL DEFAULT false,
    ADD COLUMN aggtrade_bitget_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_1m_bitget_futures boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_1m_bitget_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_5m_bitget_futures boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_5m_bitget_spot boolean NOT NULL DEFAULT false;
