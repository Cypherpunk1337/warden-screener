-- +goose Up
CREATE TABLE IF NOT EXISTS bybit_spot_symbols (
    symbol     TEXT PRIMARY KEY,
    status     TEXT NOT NULL,
    base_asset TEXT NOT NULL,
    tick_size  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS bybit_linear_symbols (
    symbol     TEXT PRIMARY KEY,
    status     TEXT NOT NULL,
    base_asset TEXT NOT NULL,
    tick_size  TEXT NOT NULL
);
