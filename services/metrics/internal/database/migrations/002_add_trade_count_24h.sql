-- +goose Up
ALTER TABLE metrics ADD COLUMN IF NOT EXISTS trade_count_24h BIGINT;
