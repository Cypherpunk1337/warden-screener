-- +goose Up
ALTER TABLE levels ADD COLUMN IF NOT EXISTS timeframe TEXT NOT NULL DEFAULT '1m';
ALTER TABLE levels ALTER COLUMN timeframe DROP DEFAULT;
ALTER TABLE levels ADD COLUMN IF NOT EXISTS touch_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE levels ADD COLUMN IF NOT EXISTS touches TIMESTAMPTZ[] NOT NULL DEFAULT '{}';

-- +goose StatementBegin
DO $$
DECLARE c text;
BEGIN
    FOR c IN
        SELECT conname FROM pg_constraint
        WHERE conrelid = 'levels'::regclass AND contype = 'u'
    LOOP
        EXECUTE 'ALTER TABLE levels DROP CONSTRAINT ' || quote_ident(c);
    END LOOP;
END $$;
-- +goose StatementEnd

ALTER TABLE levels ADD CONSTRAINT levels_unique_key
    UNIQUE (exchange, market_type, symbol, side, timeframe, level_timestamp);

DROP INDEX IF EXISTS idx_levels_active;
CREATE INDEX IF NOT EXISTS idx_levels_symbol_tf ON levels (exchange, market_type, symbol, timeframe);
