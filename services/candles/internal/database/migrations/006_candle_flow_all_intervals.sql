-- +goose Up
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOR t IN SELECT tablename FROM pg_tables WHERE tablename LIKE 'candles\_%' LOOP
        EXECUTE format('ALTER TABLE %I ADD COLUMN IF NOT EXISTS trade_count BIGINT', t);
        EXECUTE format('ALTER TABLE %I ADD COLUMN IF NOT EXISTS taker_buy_volume_usdt DOUBLE PRECISION', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOR t IN SELECT tablename FROM pg_tables WHERE tablename LIKE 'candles\_%' AND tablename NOT LIKE '%\_1m' LOOP
        EXECUTE format('ALTER TABLE %I DROP COLUMN IF EXISTS trade_count', t);
        EXECUTE format('ALTER TABLE %I DROP COLUMN IF EXISTS taker_buy_volume_usdt', t);
    END LOOP;
END $$;
-- +goose StatementEnd
