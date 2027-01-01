-- +goose Up
CREATE TABLE IF NOT EXISTS binance_spot_symbols (
    symbol          TEXT PRIMARY KEY,
    status          TEXT NOT NULL,
    tick_size       TEXT NOT NULL,
    volume_24h_usdt NUMERIC NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS binance_futures_symbols (
    symbol          TEXT PRIMARY KEY,
    status          TEXT NOT NULL,
    tick_size       TEXT NOT NULL,
    volume_24h_usdt NUMERIC NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS densities (
    id               SERIAL PRIMARY KEY,
    exchange         TEXT NOT NULL,
    market_type      TEXT NOT NULL,
    symbol           TEXT NOT NULL,
    side             TEXT NOT NULL,
    price            NUMERIC NOT NULL,
    volume_usdt      NUMERIC NOT NULL,
    state            TEXT NOT NULL,
    size_class       TEXT NOT NULL,
    first_seen_at    TIMESTAMPTZ NOT NULL,
    last_seen_at     TIMESTAMPTZ NOT NULL,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (exchange, market_type, symbol, side, price)
);

CREATE INDEX IF NOT EXISTS idx_densities_state
    ON densities (exchange, market_type, state);
