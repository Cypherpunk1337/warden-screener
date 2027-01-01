-- +goose Up
ALTER TABLE algo_series ADD COLUMN IF NOT EXISTS detected_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE algo_series DROP COLUMN IF EXISTS detected_at;
