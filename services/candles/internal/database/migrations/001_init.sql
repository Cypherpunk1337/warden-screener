-- +goose Up
CREATE TABLE IF NOT EXISTS binance_futures_symbols (
    symbol     TEXT PRIMARY KEY,
    status     TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS bybit_linear_symbols (
    symbol     TEXT PRIMARY KEY,
    status     TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS candles_binance_futures (
    symbol      TEXT             NOT NULL,
    open_time   BIGINT           NOT NULL,
    close_time  BIGINT           NOT NULL,
    open        DOUBLE PRECISION NOT NULL,
    high        DOUBLE PRECISION NOT NULL,
    low         DOUBLE PRECISION NOT NULL,
    close       DOUBLE PRECISION NOT NULL,
    volume_usdt DOUBLE PRECISION NOT NULL,
    PRIMARY KEY (symbol, open_time)
);

CREATE TABLE IF NOT EXISTS candles_bybit_linear (
    symbol      TEXT             NOT NULL,
    open_time   BIGINT           NOT NULL,
    close_time  BIGINT           NOT NULL,
    open        DOUBLE PRECISION NOT NULL,
    high        DOUBLE PRECISION NOT NULL,
    low         DOUBLE PRECISION NOT NULL,
    close       DOUBLE PRECISION NOT NULL,
    volume_usdt DOUBLE PRECISION NOT NULL,
    PRIMARY KEY (symbol, open_time)
);
