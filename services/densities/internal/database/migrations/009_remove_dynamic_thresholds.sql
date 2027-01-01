-- +goose Up
ALTER TABLE densities DROP COLUMN size_class;
ALTER TABLE densities ADD COLUMN base_asset TEXT NOT NULL DEFAULT '';

ALTER TABLE binance_spot_symbols DROP COLUMN volume_24h_usdt;
ALTER TABLE binance_spot_symbols ADD COLUMN base_asset TEXT NOT NULL DEFAULT '';

ALTER TABLE binance_futures_symbols DROP COLUMN volume_24h_usdt;
ALTER TABLE binance_futures_symbols ADD COLUMN base_asset TEXT NOT NULL DEFAULT '';

ALTER TABLE bybit_spot_symbols DROP COLUMN volume_24h_usdt;
ALTER TABLE bybit_spot_symbols ADD COLUMN base_asset TEXT NOT NULL DEFAULT '';

ALTER TABLE bybit_linear_symbols DROP COLUMN volume_24h_usdt;
ALTER TABLE bybit_linear_symbols ADD COLUMN base_asset TEXT NOT NULL DEFAULT '';

ALTER TABLE bitget_spot_symbols DROP COLUMN volume_24h_usdt;
ALTER TABLE bitget_spot_symbols ADD COLUMN base_asset TEXT NOT NULL DEFAULT '';

ALTER TABLE bitget_futures_symbols DROP COLUMN volume_24h_usdt;
ALTER TABLE bitget_futures_symbols ADD COLUMN base_asset TEXT NOT NULL DEFAULT '';

ALTER TABLE gate_spot_symbols DROP COLUMN volume_24h_usdt;
ALTER TABLE gate_spot_symbols ADD COLUMN base_asset TEXT NOT NULL DEFAULT '';

ALTER TABLE gate_futures_symbols DROP COLUMN volume_24h_usdt;
ALTER TABLE gate_futures_symbols ADD COLUMN base_asset TEXT NOT NULL DEFAULT '';

ALTER TABLE aster_spot_symbols DROP COLUMN volume_24h_usdt;
ALTER TABLE aster_spot_symbols ADD COLUMN base_asset TEXT NOT NULL DEFAULT '';

ALTER TABLE aster_futures_symbols DROP COLUMN volume_24h_usdt;
ALTER TABLE aster_futures_symbols ADD COLUMN base_asset TEXT NOT NULL DEFAULT '';

ALTER TABLE kucoin_spot_symbols DROP COLUMN volume_24h_usdt;
ALTER TABLE kucoin_spot_symbols ADD COLUMN base_asset TEXT NOT NULL DEFAULT '';

ALTER TABLE kucoin_futures_symbols DROP COLUMN volume_24h_usdt;
ALTER TABLE kucoin_futures_symbols ADD COLUMN base_asset TEXT NOT NULL DEFAULT '';
