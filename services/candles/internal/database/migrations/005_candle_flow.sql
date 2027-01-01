-- +goose Up
ALTER TABLE candles_binance_futures_1m
    ADD COLUMN IF NOT EXISTS trade_count BIGINT,
    ADD COLUMN IF NOT EXISTS taker_buy_volume_usdt DOUBLE PRECISION;

ALTER TABLE candles_bybit_linear_1m
    ADD COLUMN IF NOT EXISTS trade_count BIGINT,
    ADD COLUMN IF NOT EXISTS taker_buy_volume_usdt DOUBLE PRECISION;

ALTER TABLE candles_okx_swap_1m
    ADD COLUMN IF NOT EXISTS trade_count BIGINT,
    ADD COLUMN IF NOT EXISTS taker_buy_volume_usdt DOUBLE PRECISION;

-- +goose Down
ALTER TABLE candles_binance_futures_1m
    DROP COLUMN IF EXISTS trade_count,
    DROP COLUMN IF EXISTS taker_buy_volume_usdt;

ALTER TABLE candles_bybit_linear_1m
    DROP COLUMN IF EXISTS trade_count,
    DROP COLUMN IF EXISTS taker_buy_volume_usdt;

ALTER TABLE candles_okx_swap_1m
    DROP COLUMN IF EXISTS trade_count,
    DROP COLUMN IF EXISTS taker_buy_volume_usdt;
