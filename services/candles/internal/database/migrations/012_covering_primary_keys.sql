-- +goose NO TRANSACTION
-- +goose Up
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_binance_futures_1m_pkey_covering ON candles_binance_futures_1m (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_binance_futures_1m_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_binance_futures_1m'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_binance_futures_1m DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_binance_futures_1m ADD CONSTRAINT candles_binance_futures_1m_pkey PRIMARY KEY USING INDEX candles_binance_futures_1m_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_binance_futures_1m_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_binance_futures_1h_pkey_covering ON candles_binance_futures_1h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_binance_futures_1h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_binance_futures_1h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_binance_futures_1h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_binance_futures_1h ADD CONSTRAINT candles_binance_futures_1h_pkey PRIMARY KEY USING INDEX candles_binance_futures_1h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_binance_futures_1h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_binance_futures_4h_pkey_covering ON candles_binance_futures_4h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_binance_futures_4h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_binance_futures_4h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_binance_futures_4h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_binance_futures_4h ADD CONSTRAINT candles_binance_futures_4h_pkey PRIMARY KEY USING INDEX candles_binance_futures_4h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_binance_futures_4h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_binance_futures_1d_pkey_covering ON candles_binance_futures_1d (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_binance_futures_1d_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_binance_futures_1d'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_binance_futures_1d DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_binance_futures_1d ADD CONSTRAINT candles_binance_futures_1d_pkey PRIMARY KEY USING INDEX candles_binance_futures_1d_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_binance_futures_1d_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_binance_spot_1m_pkey_covering ON candles_binance_spot_1m (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_binance_spot_1m_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_binance_spot_1m'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_binance_spot_1m DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_binance_spot_1m ADD CONSTRAINT candles_binance_spot_1m_pkey PRIMARY KEY USING INDEX candles_binance_spot_1m_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_binance_spot_1m_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_binance_spot_1h_pkey_covering ON candles_binance_spot_1h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_binance_spot_1h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_binance_spot_1h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_binance_spot_1h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_binance_spot_1h ADD CONSTRAINT candles_binance_spot_1h_pkey PRIMARY KEY USING INDEX candles_binance_spot_1h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_binance_spot_1h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_binance_spot_4h_pkey_covering ON candles_binance_spot_4h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_binance_spot_4h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_binance_spot_4h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_binance_spot_4h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_binance_spot_4h ADD CONSTRAINT candles_binance_spot_4h_pkey PRIMARY KEY USING INDEX candles_binance_spot_4h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_binance_spot_4h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_binance_spot_1d_pkey_covering ON candles_binance_spot_1d (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_binance_spot_1d_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_binance_spot_1d'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_binance_spot_1d DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_binance_spot_1d ADD CONSTRAINT candles_binance_spot_1d_pkey PRIMARY KEY USING INDEX candles_binance_spot_1d_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_binance_spot_1d_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_bybit_linear_1m_pkey_covering ON candles_bybit_linear_1m (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_bybit_linear_1m_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_bybit_linear_1m'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_bybit_linear_1m DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_bybit_linear_1m ADD CONSTRAINT candles_bybit_linear_1m_pkey PRIMARY KEY USING INDEX candles_bybit_linear_1m_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_bybit_linear_1m_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_bybit_linear_1h_pkey_covering ON candles_bybit_linear_1h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_bybit_linear_1h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_bybit_linear_1h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_bybit_linear_1h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_bybit_linear_1h ADD CONSTRAINT candles_bybit_linear_1h_pkey PRIMARY KEY USING INDEX candles_bybit_linear_1h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_bybit_linear_1h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_bybit_linear_4h_pkey_covering ON candles_bybit_linear_4h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_bybit_linear_4h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_bybit_linear_4h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_bybit_linear_4h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_bybit_linear_4h ADD CONSTRAINT candles_bybit_linear_4h_pkey PRIMARY KEY USING INDEX candles_bybit_linear_4h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_bybit_linear_4h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_bybit_linear_1d_pkey_covering ON candles_bybit_linear_1d (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_bybit_linear_1d_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_bybit_linear_1d'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_bybit_linear_1d DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_bybit_linear_1d ADD CONSTRAINT candles_bybit_linear_1d_pkey PRIMARY KEY USING INDEX candles_bybit_linear_1d_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_bybit_linear_1d_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_bybit_spot_1m_pkey_covering ON candles_bybit_spot_1m (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_bybit_spot_1m_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_bybit_spot_1m'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_bybit_spot_1m DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_bybit_spot_1m ADD CONSTRAINT candles_bybit_spot_1m_pkey PRIMARY KEY USING INDEX candles_bybit_spot_1m_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_bybit_spot_1m_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_bybit_spot_1h_pkey_covering ON candles_bybit_spot_1h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_bybit_spot_1h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_bybit_spot_1h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_bybit_spot_1h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_bybit_spot_1h ADD CONSTRAINT candles_bybit_spot_1h_pkey PRIMARY KEY USING INDEX candles_bybit_spot_1h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_bybit_spot_1h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_bybit_spot_4h_pkey_covering ON candles_bybit_spot_4h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_bybit_spot_4h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_bybit_spot_4h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_bybit_spot_4h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_bybit_spot_4h ADD CONSTRAINT candles_bybit_spot_4h_pkey PRIMARY KEY USING INDEX candles_bybit_spot_4h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_bybit_spot_4h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_bybit_spot_1d_pkey_covering ON candles_bybit_spot_1d (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_bybit_spot_1d_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_bybit_spot_1d'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_bybit_spot_1d DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_bybit_spot_1d ADD CONSTRAINT candles_bybit_spot_1d_pkey PRIMARY KEY USING INDEX candles_bybit_spot_1d_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_bybit_spot_1d_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_okx_swap_1m_pkey_covering ON candles_okx_swap_1m (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_okx_swap_1m_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_okx_swap_1m'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_okx_swap_1m DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_okx_swap_1m ADD CONSTRAINT candles_okx_swap_1m_pkey PRIMARY KEY USING INDEX candles_okx_swap_1m_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_okx_swap_1m_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_okx_swap_1h_pkey_covering ON candles_okx_swap_1h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_okx_swap_1h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_okx_swap_1h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_okx_swap_1h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_okx_swap_1h ADD CONSTRAINT candles_okx_swap_1h_pkey PRIMARY KEY USING INDEX candles_okx_swap_1h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_okx_swap_1h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_okx_swap_4h_pkey_covering ON candles_okx_swap_4h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_okx_swap_4h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_okx_swap_4h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_okx_swap_4h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_okx_swap_4h ADD CONSTRAINT candles_okx_swap_4h_pkey PRIMARY KEY USING INDEX candles_okx_swap_4h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_okx_swap_4h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_okx_swap_1d_pkey_covering ON candles_okx_swap_1d (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_okx_swap_1d_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_okx_swap_1d'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_okx_swap_1d DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_okx_swap_1d ADD CONSTRAINT candles_okx_swap_1d_pkey PRIMARY KEY USING INDEX candles_okx_swap_1d_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_okx_swap_1d_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_okx_spot_1m_pkey_covering ON candles_okx_spot_1m (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_okx_spot_1m_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_okx_spot_1m'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_okx_spot_1m DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_okx_spot_1m ADD CONSTRAINT candles_okx_spot_1m_pkey PRIMARY KEY USING INDEX candles_okx_spot_1m_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_okx_spot_1m_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_okx_spot_1h_pkey_covering ON candles_okx_spot_1h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_okx_spot_1h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_okx_spot_1h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_okx_spot_1h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_okx_spot_1h ADD CONSTRAINT candles_okx_spot_1h_pkey PRIMARY KEY USING INDEX candles_okx_spot_1h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_okx_spot_1h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_okx_spot_4h_pkey_covering ON candles_okx_spot_4h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_okx_spot_4h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_okx_spot_4h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_okx_spot_4h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_okx_spot_4h ADD CONSTRAINT candles_okx_spot_4h_pkey PRIMARY KEY USING INDEX candles_okx_spot_4h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_okx_spot_4h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_okx_spot_1d_pkey_covering ON candles_okx_spot_1d (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_okx_spot_1d_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_okx_spot_1d'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_okx_spot_1d DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_okx_spot_1d ADD CONSTRAINT candles_okx_spot_1d_pkey PRIMARY KEY USING INDEX candles_okx_spot_1d_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_okx_spot_1d_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_gate_spot_1m_pkey_covering ON candles_gate_spot_1m (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_gate_spot_1m_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_gate_spot_1m'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_gate_spot_1m DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_gate_spot_1m ADD CONSTRAINT candles_gate_spot_1m_pkey PRIMARY KEY USING INDEX candles_gate_spot_1m_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_gate_spot_1m_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_gate_spot_1h_pkey_covering ON candles_gate_spot_1h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_gate_spot_1h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_gate_spot_1h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_gate_spot_1h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_gate_spot_1h ADD CONSTRAINT candles_gate_spot_1h_pkey PRIMARY KEY USING INDEX candles_gate_spot_1h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_gate_spot_1h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_gate_spot_4h_pkey_covering ON candles_gate_spot_4h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_gate_spot_4h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_gate_spot_4h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_gate_spot_4h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_gate_spot_4h ADD CONSTRAINT candles_gate_spot_4h_pkey PRIMARY KEY USING INDEX candles_gate_spot_4h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_gate_spot_4h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_gate_spot_1d_pkey_covering ON candles_gate_spot_1d (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_gate_spot_1d_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_gate_spot_1d'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_gate_spot_1d DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_gate_spot_1d ADD CONSTRAINT candles_gate_spot_1d_pkey PRIMARY KEY USING INDEX candles_gate_spot_1d_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_gate_spot_1d_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_gate_futures_1m_pkey_covering ON candles_gate_futures_1m (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_gate_futures_1m_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_gate_futures_1m'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_gate_futures_1m DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_gate_futures_1m ADD CONSTRAINT candles_gate_futures_1m_pkey PRIMARY KEY USING INDEX candles_gate_futures_1m_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_gate_futures_1m_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_gate_futures_1h_pkey_covering ON candles_gate_futures_1h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_gate_futures_1h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_gate_futures_1h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_gate_futures_1h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_gate_futures_1h ADD CONSTRAINT candles_gate_futures_1h_pkey PRIMARY KEY USING INDEX candles_gate_futures_1h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_gate_futures_1h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_gate_futures_4h_pkey_covering ON candles_gate_futures_4h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_gate_futures_4h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_gate_futures_4h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_gate_futures_4h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_gate_futures_4h ADD CONSTRAINT candles_gate_futures_4h_pkey PRIMARY KEY USING INDEX candles_gate_futures_4h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_gate_futures_4h_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_gate_futures_1d_pkey_covering ON candles_gate_futures_1d (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_gate_futures_1d_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_gate_futures_1d'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_gate_futures_1d DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_gate_futures_1d ADD CONSTRAINT candles_gate_futures_1d_pkey PRIMARY KEY USING INDEX candles_gate_futures_1d_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS idx_candles_gate_futures_1d_prices;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_futures_1m_pkey_covering ON candles_aster_futures_1m (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_aster_futures_1m_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_aster_futures_1m'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_aster_futures_1m DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_aster_futures_1m ADD CONSTRAINT candles_aster_futures_1m_pkey PRIMARY KEY USING INDEX candles_aster_futures_1m_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS candles_aster_futures_1m_symbol_open_time_high_low_close_idx;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_futures_1h_pkey_covering ON candles_aster_futures_1h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_aster_futures_1h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_aster_futures_1h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_aster_futures_1h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_aster_futures_1h ADD CONSTRAINT candles_aster_futures_1h_pkey PRIMARY KEY USING INDEX candles_aster_futures_1h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS candles_aster_futures_1h_symbol_open_time_high_low_close_idx;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_futures_4h_pkey_covering ON candles_aster_futures_4h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_aster_futures_4h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_aster_futures_4h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_aster_futures_4h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_aster_futures_4h ADD CONSTRAINT candles_aster_futures_4h_pkey PRIMARY KEY USING INDEX candles_aster_futures_4h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS candles_aster_futures_4h_symbol_open_time_high_low_close_idx;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_futures_1d_pkey_covering ON candles_aster_futures_1d (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_aster_futures_1d_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_aster_futures_1d'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_aster_futures_1d DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_aster_futures_1d ADD CONSTRAINT candles_aster_futures_1d_pkey PRIMARY KEY USING INDEX candles_aster_futures_1d_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS candles_aster_futures_1d_symbol_open_time_high_low_close_idx;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_spot_1m_pkey_covering ON candles_aster_spot_1m (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_aster_spot_1m_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_aster_spot_1m'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_aster_spot_1m DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_aster_spot_1m ADD CONSTRAINT candles_aster_spot_1m_pkey PRIMARY KEY USING INDEX candles_aster_spot_1m_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS candles_aster_spot_1m_symbol_open_time_high_low_close_idx;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_spot_1h_pkey_covering ON candles_aster_spot_1h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_aster_spot_1h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_aster_spot_1h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_aster_spot_1h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_aster_spot_1h ADD CONSTRAINT candles_aster_spot_1h_pkey PRIMARY KEY USING INDEX candles_aster_spot_1h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS candles_aster_spot_1h_symbol_open_time_high_low_close_idx;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_spot_4h_pkey_covering ON candles_aster_spot_4h (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_aster_spot_4h_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_aster_spot_4h'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_aster_spot_4h DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_aster_spot_4h ADD CONSTRAINT candles_aster_spot_4h_pkey PRIMARY KEY USING INDEX candles_aster_spot_4h_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS candles_aster_spot_4h_symbol_open_time_high_low_close_idx;
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_spot_1d_pkey_covering ON candles_aster_spot_1d (symbol, open_time) INCLUDE (high, low, close);
-- +goose StatementBegin
DO $$
DECLARE
    pk text;
BEGIN
    IF to_regclass('candles_aster_spot_1d_pkey_covering') IS NULL THEN
        RETURN;
    END IF;
    SELECT conname INTO pk FROM pg_constraint WHERE conrelid = 'candles_aster_spot_1d'::regclass AND contype = 'p';
    IF pk IS NOT NULL THEN
        EXECUTE format('ALTER TABLE candles_aster_spot_1d DROP CONSTRAINT %I', pk);
    END IF;
    ALTER TABLE candles_aster_spot_1d ADD CONSTRAINT candles_aster_spot_1d_pkey PRIMARY KEY USING INDEX candles_aster_spot_1d_pkey_covering;
END
$$;
-- +goose StatementEnd
DROP INDEX CONCURRENTLY IF EXISTS candles_aster_spot_1d_symbol_open_time_high_low_close_idx;

-- +goose Down
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_binance_futures_1m_prices ON candles_binance_futures_1m (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_binance_futures_1h_prices ON candles_binance_futures_1h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_binance_futures_4h_prices ON candles_binance_futures_4h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_binance_futures_1d_prices ON candles_binance_futures_1d (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_binance_spot_1m_prices ON candles_binance_spot_1m (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_binance_spot_1h_prices ON candles_binance_spot_1h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_binance_spot_4h_prices ON candles_binance_spot_4h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_binance_spot_1d_prices ON candles_binance_spot_1d (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_bybit_linear_1m_prices ON candles_bybit_linear_1m (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_bybit_linear_1h_prices ON candles_bybit_linear_1h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_bybit_linear_4h_prices ON candles_bybit_linear_4h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_bybit_linear_1d_prices ON candles_bybit_linear_1d (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_bybit_spot_1m_prices ON candles_bybit_spot_1m (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_bybit_spot_1h_prices ON candles_bybit_spot_1h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_bybit_spot_4h_prices ON candles_bybit_spot_4h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_bybit_spot_1d_prices ON candles_bybit_spot_1d (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_okx_swap_1m_prices ON candles_okx_swap_1m (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_okx_swap_1h_prices ON candles_okx_swap_1h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_okx_swap_4h_prices ON candles_okx_swap_4h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_okx_swap_1d_prices ON candles_okx_swap_1d (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_okx_spot_1m_prices ON candles_okx_spot_1m (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_okx_spot_1h_prices ON candles_okx_spot_1h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_okx_spot_4h_prices ON candles_okx_spot_4h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_okx_spot_1d_prices ON candles_okx_spot_1d (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_gate_spot_1m_prices ON candles_gate_spot_1m (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_gate_spot_1h_prices ON candles_gate_spot_1h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_gate_spot_4h_prices ON candles_gate_spot_4h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_gate_spot_1d_prices ON candles_gate_spot_1d (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_gate_futures_1m_prices ON candles_gate_futures_1m (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_gate_futures_1h_prices ON candles_gate_futures_1h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_gate_futures_4h_prices ON candles_gate_futures_4h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_candles_gate_futures_1d_prices ON candles_gate_futures_1d (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_futures_1m_symbol_open_time_high_low_close_idx ON candles_aster_futures_1m (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_futures_1h_symbol_open_time_high_low_close_idx ON candles_aster_futures_1h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_futures_4h_symbol_open_time_high_low_close_idx ON candles_aster_futures_4h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_futures_1d_symbol_open_time_high_low_close_idx ON candles_aster_futures_1d (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_spot_1m_symbol_open_time_high_low_close_idx ON candles_aster_spot_1m (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_spot_1h_symbol_open_time_high_low_close_idx ON candles_aster_spot_1h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_spot_4h_symbol_open_time_high_low_close_idx ON candles_aster_spot_4h (symbol, open_time) INCLUDE (high, low, close);
CREATE INDEX CONCURRENTLY IF NOT EXISTS candles_aster_spot_1d_symbol_open_time_high_low_close_idx ON candles_aster_spot_1d (symbol, open_time) INCLUDE (high, low, close);
