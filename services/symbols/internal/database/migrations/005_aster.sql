-- +goose Up
CREATE TABLE IF NOT EXISTS aster_spot_symbols (
    symbol     TEXT PRIMARY KEY,
    status     TEXT NOT NULL,
    base_asset TEXT NOT NULL,
    tick_size  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS aster_futures_symbols (
    symbol     TEXT PRIMARY KEY,
    status     TEXT NOT NULL,
    base_asset TEXT NOT NULL,
    tick_size  TEXT NOT NULL
);
