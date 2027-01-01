-- +goose Up
CREATE TABLE IF NOT EXISTS impulses (
    id                BIGSERIAL PRIMARY KEY,
    base_asset        TEXT NOT NULL,
    symbol            TEXT NOT NULL,
    exchange          TEXT NOT NULL,
    market_type       TEXT NOT NULL,
    direction         TEXT NOT NULL,
    base_price        NUMERIC NOT NULL,
    price             NUMERIC NOT NULL,
    distance          NUMERIC NOT NULL,
    timestamp         TIMESTAMPTZ NOT NULL,
    total_buy_volume  NUMERIC NOT NULL,
    total_sell_volume NUMERIC NOT NULL,
    net_volume        NUMERIC NOT NULL,
    trades_count      INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_impulses_timestamp ON impulses (timestamp);
CREATE INDEX IF NOT EXISTS idx_impulses_symbol ON impulses (symbol);
CREATE INDEX IF NOT EXISTS idx_impulses_exchange_market ON impulses (exchange, market_type);
