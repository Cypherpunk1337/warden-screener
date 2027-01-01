-- +goose Up
CREATE TABLE IF NOT EXISTS candles_aster_futures_1m (LIKE candles_binance_futures_1m INCLUDING ALL);
CREATE TABLE IF NOT EXISTS candles_aster_futures_1h (LIKE candles_binance_futures_1h INCLUDING ALL);
CREATE TABLE IF NOT EXISTS candles_aster_futures_4h (LIKE candles_binance_futures_4h INCLUDING ALL);
CREATE TABLE IF NOT EXISTS candles_aster_futures_1d (LIKE candles_binance_futures_1d INCLUDING ALL);
CREATE TABLE IF NOT EXISTS candles_aster_spot_1m (LIKE candles_binance_futures_1m INCLUDING ALL);
CREATE TABLE IF NOT EXISTS candles_aster_spot_1h (LIKE candles_binance_futures_1h INCLUDING ALL);
CREATE TABLE IF NOT EXISTS candles_aster_spot_4h (LIKE candles_binance_futures_4h INCLUDING ALL);
CREATE TABLE IF NOT EXISTS candles_aster_spot_1d (LIKE candles_binance_futures_1d INCLUDING ALL);
