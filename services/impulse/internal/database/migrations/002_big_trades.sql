-- +goose Up
CREATE TABLE IF NOT EXISTS big_trades (
    id          BIGSERIAL PRIMARY KEY,
    base_asset  TEXT NOT NULL,
    symbol      TEXT NOT NULL,
    exchange    TEXT NOT NULL,
    market_type TEXT NOT NULL,
    side        TEXT NOT NULL,
    notional    NUMERIC NOT NULL,
    qty         NUMERIC NOT NULL,
    first_price NUMERIC NOT NULL,
    last_price  NUMERIC NOT NULL,
    move_pct    NUMERIC NOT NULL,
    levels      INTEGER NOT NULL,
    trades      INTEGER NOT NULL,
    timestamp   TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_big_trades_timestamp ON big_trades (timestamp);
CREATE INDEX IF NOT EXISTS idx_big_trades_lookup ON big_trades (exchange, market_type, symbol, timestamp DESC);

-- +goose Down
DROP TABLE IF EXISTS big_trades;
