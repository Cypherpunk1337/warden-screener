-- +goose Up
DROP TABLE IF EXISTS custom_alert_events;

ALTER TABLE custom_alerts
    ADD COLUMN IF NOT EXISTS last_fired_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE custom_alerts
    DROP COLUMN IF EXISTS last_fired_at;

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
