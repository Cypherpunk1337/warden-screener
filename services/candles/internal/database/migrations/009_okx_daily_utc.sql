-- +goose Up
DELETE FROM candles_okx_swap_1d WHERE open_time % 86400000 <> 0;
DELETE FROM candles_okx_spot_1d WHERE open_time % 86400000 <> 0;
