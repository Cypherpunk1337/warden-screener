-- +goose Up
CREATE TABLE IF NOT EXISTS trend_alerts (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id               UUID NOT NULL,
    exchange              TEXT NOT NULL,
    market                TEXT NOT NULL,
    symbol                TEXT NOT NULL,
    t1                    BIGINT NOT NULL,
    p1                    NUMERIC(30, 10) NOT NULL,
    t2                    BIGINT NOT NULL,
    p2                    NUMERIC(30, 10) NOT NULL,
    direction             TEXT NOT NULL,
    status                TEXT NOT NULL DEFAULT 'active',
    triggered_at          TIMESTAMPTZ,
    triggered_price       NUMERIC(30, 10),
    triggered_line_value  NUMERIC(30, 10),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_trend_alerts_user_status ON trend_alerts (user_id, status);
CREATE INDEX IF NOT EXISTS idx_trend_alerts_active_lookup ON trend_alerts (exchange, market, symbol) WHERE status = 'active';

-- +goose Down
DROP TABLE IF EXISTS trend_alerts;
