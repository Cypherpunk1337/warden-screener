-- +goose Up
CREATE TABLE IF NOT EXISTS window_minutes (
    exchange     TEXT   NOT NULL,
    market_type  TEXT   NOT NULL,
    symbol       TEXT   NOT NULL,
    minute       BIGINT NOT NULL,
    volume_usd   DOUBLE PRECISION NOT NULL,
    buy_usd      DOUBLE PRECISION NOT NULL,
    sell_usd     DOUBLE PRECISION NOT NULL,
    trade_count  BIGINT NOT NULL,
    max_trade_usd DOUBLE PRECISION NOT NULL,
    max_is_buy   BOOLEAN NOT NULL,
    open         DOUBLE PRECISION NOT NULL,
    high         DOUBLE PRECISION NOT NULL,
    low          DOUBLE PRECISION NOT NULL,
    close        DOUBLE PRECISION NOT NULL,
    PRIMARY KEY (exchange, market_type, symbol, minute)
);

CREATE INDEX IF NOT EXISTS idx_window_minutes_prune ON window_minutes (exchange, market_type, minute);

-- +goose Down
DROP TABLE IF EXISTS window_minutes;
