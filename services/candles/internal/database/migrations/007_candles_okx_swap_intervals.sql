-- +goose Up
CREATE TABLE IF NOT EXISTS candles_okx_swap_1h (
    symbol                TEXT             NOT NULL,
    open_time             BIGINT           NOT NULL,
    close_time            BIGINT           NOT NULL,
    open                  DOUBLE PRECISION NOT NULL,
    high                  DOUBLE PRECISION NOT NULL,
    low                   DOUBLE PRECISION NOT NULL,
    close                 DOUBLE PRECISION NOT NULL,
    volume_usdt           DOUBLE PRECISION NOT NULL,
    trade_count           BIGINT,
    taker_buy_volume_usdt DOUBLE PRECISION,
    PRIMARY KEY (symbol, open_time)
);

CREATE TABLE IF NOT EXISTS candles_okx_swap_4h (
    symbol                TEXT             NOT NULL,
    open_time             BIGINT           NOT NULL,
    close_time            BIGINT           NOT NULL,
    open                  DOUBLE PRECISION NOT NULL,
    high                  DOUBLE PRECISION NOT NULL,
    low                   DOUBLE PRECISION NOT NULL,
    close                 DOUBLE PRECISION NOT NULL,
    volume_usdt           DOUBLE PRECISION NOT NULL,
    trade_count           BIGINT,
    taker_buy_volume_usdt DOUBLE PRECISION,
    PRIMARY KEY (symbol, open_time)
);

CREATE TABLE IF NOT EXISTS candles_okx_swap_1d (
    symbol                TEXT             NOT NULL,
    open_time             BIGINT           NOT NULL,
    close_time            BIGINT           NOT NULL,
    open                  DOUBLE PRECISION NOT NULL,
    high                  DOUBLE PRECISION NOT NULL,
    low                   DOUBLE PRECISION NOT NULL,
    close                 DOUBLE PRECISION NOT NULL,
    volume_usdt           DOUBLE PRECISION NOT NULL,
    trade_count           BIGINT,
    taker_buy_volume_usdt DOUBLE PRECISION,
    PRIMARY KEY (symbol, open_time)
);
