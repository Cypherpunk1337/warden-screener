-- +goose Up
CREATE TABLE IF NOT EXISTS gate_spot_symbols (
    symbol     TEXT PRIMARY KEY,
    status     TEXT NOT NULL,
    base_asset TEXT NOT NULL,
    tick_size  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS gate_futures_symbols (
    symbol            TEXT PRIMARY KEY,
    status            TEXT NOT NULL,
    base_asset        TEXT NOT NULL,
    tick_size         TEXT NOT NULL,
    quanto_multiplier TEXT NOT NULL DEFAULT '1'
);

ALTER TABLE gate_futures_symbols ADD COLUMN IF NOT EXISTS quanto_multiplier TEXT NOT NULL DEFAULT '1';
