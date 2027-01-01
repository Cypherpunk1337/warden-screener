-- +goose Up
CREATE TABLE IF NOT EXISTS bybit_spot_symbols (
    symbol          TEXT PRIMARY KEY,
    status          TEXT NOT NULL,
    tick_size       TEXT NOT NULL,
    volume_24h_usdt NUMERIC NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS bybit_linear_symbols (
    symbol          TEXT PRIMARY KEY,
    status          TEXT NOT NULL,
    tick_size       TEXT NOT NULL,
    volume_24h_usdt NUMERIC NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
