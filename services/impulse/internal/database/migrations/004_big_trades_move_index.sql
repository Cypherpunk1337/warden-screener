-- +goose NO TRANSACTION
-- +goose Up
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_big_trades_abs_move ON big_trades ((abs(move_pct)), timestamp DESC);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS idx_big_trades_abs_move;
