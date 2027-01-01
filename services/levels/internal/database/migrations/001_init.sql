-- +goose Up
CREATE TABLE IF NOT EXISTS levels (
    id BIGSERIAL PRIMARY KEY,
    exchange TEXT NOT NULL,
    market_type TEXT NOT NULL,
    symbol TEXT NOT NULL,
    side TEXT NOT NULL,
    price NUMERIC NOT NULL,
    level_timestamp TIMESTAMPTZ NOT NULL,
    breakout BOOLEAN NOT NULL DEFAULT FALSE,
    breakout_timestamp TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(exchange, market_type, symbol, side, price, level_timestamp)
);

CREATE INDEX IF NOT EXISTS idx_levels_symbol ON levels (exchange, market_type, symbol);
CREATE INDEX IF NOT EXISTS idx_levels_active ON levels (exchange, market_type, symbol, side) WHERE breakout = FALSE;

CREATE TABLE IF NOT EXISTS level_events (
    id BIGSERIAL PRIMARY KEY,
    level_id BIGINT NOT NULL REFERENCES levels(id) ON DELETE CASCADE,
    exchange TEXT NOT NULL,
    market_type TEXT NOT NULL,
    symbol TEXT NOT NULL,
    side TEXT NOT NULL,
    level_price NUMERIC NOT NULL,
    event_type TEXT NOT NULL,
    candle_open_time TIMESTAMPTZ NOT NULL,
    deviation_percent NUMERIC NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_level_events_level ON level_events (level_id);
CREATE INDEX IF NOT EXISTS idx_level_events_symbol ON level_events (exchange, market_type, symbol);
