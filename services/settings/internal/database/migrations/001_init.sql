-- +goose Up
CREATE TABLE user_settings (
    user_id    UUID        NOT NULL,
    schema     INT         NOT NULL,
    rev        BIGINT      NOT NULL,
    data       JSONB       NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, schema)
);

CREATE TABLE user_settings_history (
    id                 BIGSERIAL   PRIMARY KEY,
    user_id            UUID        NOT NULL,
    schema             INT         NOT NULL,
    rev                BIGINT      NOT NULL,
    data               JSONB       NOT NULL,
    version_updated_at TIMESTAMPTZ NOT NULL,
    reason             TEXT        NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX user_settings_history_user_idx ON user_settings_history (user_id, schema, id DESC);

CREATE TABLE user_drawings (
    user_id    UUID        NOT NULL,
    id         TEXT        NOT NULL,
    market     TEXT        NOT NULL,
    data       JSONB       NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, id)
);

CREATE INDEX user_drawings_market_idx ON user_drawings (user_id, market);

-- +goose Down
DROP TABLE user_drawings;
DROP TABLE user_settings_history;
DROP TABLE user_settings;
