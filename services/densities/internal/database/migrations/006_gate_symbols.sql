-- +goose Up
CREATE TABLE IF NOT EXISTS gate_spot_symbols (
    symbol          TEXT PRIMARY KEY,
    status          TEXT NOT NULL,
    tick_size       TEXT NOT NULL,
    volume_24h_usdt NUMERIC NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS gate_futures_symbols (
    symbol            TEXT PRIMARY KEY,
    status            TEXT NOT NULL,
    tick_size         TEXT NOT NULL,
    volume_24h_usdt   NUMERIC NOT NULL DEFAULT 0,
    quanto_multiplier TEXT NOT NULL DEFAULT '1',
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
