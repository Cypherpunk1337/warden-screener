-- +goose Up
CREATE TABLE IF NOT EXISTS alerts (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL,
    exchange        TEXT NOT NULL,
    market          TEXT NOT NULL,
    symbol          TEXT NOT NULL,
    price           NUMERIC(30, 10) NOT NULL,
    status          TEXT NOT NULL DEFAULT 'active',
    triggered_at    TIMESTAMPTZ,
    triggered_price NUMERIC(30, 10),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_alerts_user_status ON alerts (user_id, status);
CREATE INDEX IF NOT EXISTS idx_alerts_active_lookup ON alerts (exchange, market, symbol) WHERE status = 'active';
