-- +goose Up
CREATE TABLE IF NOT EXISTS window_coverage (
    market     TEXT NOT NULL,
    window_name TEXT NOT NULL,
    incomplete BOOLEAN NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (market, window_name)
);

-- +goose Down
DROP TABLE IF EXISTS window_coverage;
