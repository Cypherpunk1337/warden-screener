-- +goose Up
CREATE TABLE IF NOT EXISTS candles_okx_swap (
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
