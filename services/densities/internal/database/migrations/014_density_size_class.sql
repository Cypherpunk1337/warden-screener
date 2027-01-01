-- +goose Up
ALTER TABLE densities
    ADD COLUMN IF NOT EXISTS size_class TEXT NOT NULL DEFAULT 'small',
    ADD COLUMN IF NOT EXISTS avg_level_usdt NUMERIC NOT NULL DEFAULT 0;

ALTER TABLE user_density_preferences
    ADD COLUMN IF NOT EXISTS hidden_assets TEXT[] NOT NULL DEFAULT '{}';

