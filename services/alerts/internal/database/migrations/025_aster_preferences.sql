-- +goose Up
ALTER TABLE user_alert_preferences
    ADD COLUMN aggtrade_aster_futures boolean NOT NULL DEFAULT false,
    ADD COLUMN aggtrade_aster_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_1m_aster_futures boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_1m_aster_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_5m_aster_futures boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_5m_aster_spot boolean NOT NULL DEFAULT false;
