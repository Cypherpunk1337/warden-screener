-- +goose Up
CREATE TABLE IF NOT EXISTS trend_lines (
    id BIGSERIAL PRIMARY KEY,
    exchange TEXT NOT NULL,
    market_type TEXT NOT NULL,
    symbol TEXT NOT NULL,
    timeframe TEXT NOT NULL,
    side TEXT NOT NULL,
    slope DOUBLE PRECISION NOT NULL,
    start_time TIMESTAMPTZ NOT NULL,
    start_price NUMERIC NOT NULL,
    end_time TIMESTAMPTZ NOT NULL,
    end_price NUMERIC NOT NULL,
    touch_count INTEGER NOT NULL,
    touches TIMESTAMPTZ[] NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_trend_lines_symbol_tf ON trend_lines (exchange, market_type, symbol, timeframe);
