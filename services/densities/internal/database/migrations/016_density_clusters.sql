-- +goose Up
CREATE TABLE IF NOT EXISTS density_clusters (
    exchange          TEXT NOT NULL,
    market_type       TEXT NOT NULL,
    cluster_id        TEXT NOT NULL,
    symbol            TEXT NOT NULL,
    base_asset        TEXT NOT NULL,
    side              TEXT NOT NULL,
    price             NUMERIC NOT NULL,
    price_from        NUMERIC NOT NULL,
    price_to          NUMERIC NOT NULL,
    volume_usdt       NUMERIC NOT NULL,
    avg_level_usdt    NUMERIC NOT NULL,
    size_class        TEXT NOT NULL,
    levels            JSONB NOT NULL,
    first_seen_at     TIMESTAMPTZ NOT NULL,
    last_seen_at      TIMESTAMPTZ NOT NULL,
    mid_price         NUMERIC NOT NULL,
    distance_percent  NUMERIC NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (exchange, market_type, cluster_id)
);
