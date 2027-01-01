-- +goose Up
CREATE TABLE IF NOT EXISTS twap_orders (
    twap_id              BIGINT PRIMARY KEY,
    hash                 TEXT,
    user_address         TEXT NOT NULL,
    coin                 TEXT NOT NULL,
    market_type          TEXT NOT NULL,
    side                 TEXT NOT NULL,
    sz                   NUMERIC NOT NULL,
    minutes              INTEGER NOT NULL,
    randomize            BOOLEAN NOT NULL,
    reduce_only          BOOLEAN NOT NULL,
    started_at           TIMESTAMPTZ NOT NULL,
    executed_sz          NUMERIC NOT NULL DEFAULT 0,
    executed_ntl         NUMERIC NOT NULL DEFAULT 0,
    total_ntl_at_detect  NUMERIC NOT NULL,
    status               TEXT NOT NULL CHECK (status IN ('activated','finished','terminated','error')),
    description          TEXT,
    published_milestones JSONB NOT NULL DEFAULT '[]'::jsonb,
    detected_at          TIMESTAMPTZ NOT NULL,
    last_seen_at         TIMESTAMPTZ NOT NULL,
    finalized_at         TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_twap_orders_user ON twap_orders (user_address);
CREATE INDEX IF NOT EXISTS idx_twap_orders_status ON twap_orders (status);
CREATE INDEX IF NOT EXISTS idx_twap_orders_detected_at ON twap_orders (detected_at);

-- +goose Down
DROP TABLE IF EXISTS twap_orders;
