-- +goose Up
ALTER TABLE user_alert_preferences
    ADD COLUMN aggtrade_kucoin_futures boolean NOT NULL DEFAULT false,
    ADD COLUMN aggtrade_kucoin_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_1m_kucoin_futures boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_1m_kucoin_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_5m_kucoin_futures boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_5m_kucoin_spot boolean NOT NULL DEFAULT false;
