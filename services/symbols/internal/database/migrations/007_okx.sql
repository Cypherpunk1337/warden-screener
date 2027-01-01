-- +goose Up
CREATE TABLE IF NOT EXISTS okx_spot_symbols (
    symbol     TEXT PRIMARY KEY,
    status     TEXT NOT NULL,
    base_asset TEXT NOT NULL,
    tick_size  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS okx_swap_symbols (
    symbol     TEXT PRIMARY KEY,
    status     TEXT NOT NULL,
    base_asset TEXT NOT NULL,
    tick_size  TEXT NOT NULL,
    multiplier TEXT NOT NULL DEFAULT '1'
);
