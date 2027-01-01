-- +goose Up
CREATE TABLE IF NOT EXISTS kline_impulses (
    id          BIGSERIAL PRIMARY KEY,
    base_asset  TEXT NOT NULL,
    symbol      TEXT NOT NULL,
    exchange    TEXT NOT NULL,
    market_type TEXT NOT NULL,
    interval    TEXT NOT NULL,
    direction   TEXT NOT NULL,
    percent     NUMERIC NOT NULL,
    timestamp   TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_kline_impulses_timestamp ON kline_impulses (timestamp);
CREATE INDEX IF NOT EXISTS idx_kline_impulses_lookup ON kline_impulses (exchange, market_type, interval, timestamp DESC);

-- +goose Down
DROP TABLE IF EXISTS kline_impulses;
