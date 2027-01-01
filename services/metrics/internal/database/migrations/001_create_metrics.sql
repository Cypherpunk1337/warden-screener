-- +goose Up
CREATE TABLE IF NOT EXISTS metrics (
    exchange          TEXT NOT NULL,
    market_type       TEXT NOT NULL,
    symbol            TEXT NOT NULL,
    volume24h_usdt    DOUBLE PRECISION,
    change24h_pct     DOUBLE PRECISION,
    natr              DOUBLE PRECISION,
    correlation       DOUBLE PRECISION,
    range_5m          DOUBLE PRECISION,
    ticker_updated_at TIMESTAMPTZ,
    candle_updated_at TIMESTAMPTZ,
    PRIMARY KEY (exchange, market_type, symbol)
);
