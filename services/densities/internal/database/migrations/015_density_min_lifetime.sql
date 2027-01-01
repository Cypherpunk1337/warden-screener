-- +goose Up
ALTER TABLE user_density_preferences
    ADD COLUMN IF NOT EXISTS min_lifetime_seconds INTEGER NOT NULL DEFAULT 300;
