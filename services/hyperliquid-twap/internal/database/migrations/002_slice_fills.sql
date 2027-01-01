-- +goose Up
CREATE TABLE IF NOT EXISTS twap_slice_fills (
    id            BIGSERIAL PRIMARY KEY,
    twap_id       BIGINT NOT NULL,
    time          TIMESTAMPTZ NOT NULL,
    px            NUMERIC NOT NULL,
    sz            NUMERIC NOT NULL,
    side          TEXT NOT NULL,
    dir           TEXT,
    oid           BIGINT,
    tid           BIGINT,
    hash          TEXT,
    UNIQUE (oid, tid)
);

CREATE INDEX IF NOT EXISTS idx_twap_slice_fills_twap_id_time
    ON twap_slice_fills (twap_id, time);

-- +goose Down
DROP TABLE IF EXISTS twap_slice_fills;
