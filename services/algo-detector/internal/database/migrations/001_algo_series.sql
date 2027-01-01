-- +goose Up
CREATE TABLE IF NOT EXISTS algo_series (
    id             BIGSERIAL PRIMARY KEY,
    series_id      TEXT NOT NULL UNIQUE,
    pattern        TEXT NOT NULL,
    base_asset     TEXT NOT NULL,
    symbol         TEXT NOT NULL,
    exchange       TEXT NOT NULL,
    market_type    TEXT NOT NULL,
    side           TEXT NOT NULL,
    interval_sec   NUMERIC NOT NULL,
    avg_notional   NUMERIC NOT NULL,
    total_notional NUMERIC NOT NULL,
    prints_count   INTEGER NOT NULL,
    first_price    NUMERIC NOT NULL,
    last_price     NUMERIC NOT NULL,
    move_pct       NUMERIC NOT NULL,
    started_at     TIMESTAMPTZ NOT NULL,
    last_print_at  TIMESTAMPTZ NOT NULL,
    finished_at    TIMESTAMPTZ,
    prints         JSONB
);

CREATE INDEX IF NOT EXISTS idx_algo_series_started_at ON algo_series (started_at DESC);
CREATE INDEX IF NOT EXISTS idx_algo_series_lookup ON algo_series (exchange, market_type, started_at DESC);

-- +goose Down
DROP TABLE IF EXISTS algo_series;
