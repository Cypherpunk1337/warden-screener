-- +goose Up
CREATE TABLE IF NOT EXISTS custom_alerts (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID NOT NULL,
    name             TEXT NOT NULL,
    markets          TEXT[] NOT NULL DEFAULT '{}',
    symbols          TEXT[] NOT NULL DEFAULT '{}',
    logic            TEXT NOT NULL DEFAULT 'all',
    conditions       JSONB NOT NULL,
    min_volume24h_usd NUMERIC(30, 2) NOT NULL DEFAULT 0,
    cooldown_sec     INT NOT NULL,
    telegram_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    enabled          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_custom_alerts_user ON custom_alerts (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_custom_alerts_enabled ON custom_alerts (id) WHERE enabled = TRUE;

CREATE TABLE IF NOT EXISTS custom_alert_events (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    alert_id     UUID NOT NULL REFERENCES custom_alerts (id) ON DELETE CASCADE,
    user_id      UUID NOT NULL,
    exchange     TEXT NOT NULL,
    market       TEXT NOT NULL,
    symbol       TEXT NOT NULL,
    price        NUMERIC(30, 10) NOT NULL,
    values       JSONB NOT NULL,
    triggered_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_custom_alert_events_user ON custom_alert_events (user_id, triggered_at DESC);

-- +goose Down
DROP TABLE IF EXISTS custom_alert_events;
DROP TABLE IF EXISTS custom_alerts;
