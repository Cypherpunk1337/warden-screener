-- +goose Up
CREATE TABLE IF NOT EXISTS candles_hyperliquid_futures_1m (LIKE candles_binance_futures_1m INCLUDING ALL);
CREATE TABLE IF NOT EXISTS candles_hyperliquid_futures_1h (LIKE candles_binance_futures_1h INCLUDING ALL);
CREATE TABLE IF NOT EXISTS candles_hyperliquid_futures_4h (LIKE candles_binance_futures_4h INCLUDING ALL);
CREATE TABLE IF NOT EXISTS candles_hyperliquid_futures_1d (LIKE candles_binance_futures_1d INCLUDING ALL);
