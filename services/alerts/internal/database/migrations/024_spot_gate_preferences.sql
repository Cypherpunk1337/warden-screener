-- +goose Up
ALTER TABLE user_alert_preferences
    ADD COLUMN aggtrade_binance_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN aggtrade_bybit_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN aggtrade_okx_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN aggtrade_gate_futures boolean NOT NULL DEFAULT false,
    ADD COLUMN aggtrade_gate_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_1m_binance_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_1m_bybit_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_1m_okx_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_1m_gate_futures boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_1m_gate_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_5m_binance_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_5m_bybit_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_5m_okx_spot boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_5m_gate_futures boolean NOT NULL DEFAULT false,
    ADD COLUMN kline_5m_gate_spot boolean NOT NULL DEFAULT false;
