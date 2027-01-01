-- +goose Up
ALTER TABLE IF EXISTS candles_binance_futures RENAME TO candles_binance_futures_1m;
ALTER TABLE IF EXISTS candles_bybit_linear RENAME TO candles_bybit_linear_1m;
ALTER TABLE IF EXISTS candles_okx_swap RENAME TO candles_okx_swap_1m;

CREATE TABLE IF NOT EXISTS candles_binance_futures_1h (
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

CREATE TABLE IF NOT EXISTS candles_binance_futures_4h (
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

CREATE TABLE IF NOT EXISTS candles_binance_futures_1d (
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

CREATE TABLE IF NOT EXISTS candles_bybit_linear_1h (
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

CREATE TABLE IF NOT EXISTS candles_bybit_linear_4h (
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

CREATE TABLE IF NOT EXISTS candles_bybit_linear_1d (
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
