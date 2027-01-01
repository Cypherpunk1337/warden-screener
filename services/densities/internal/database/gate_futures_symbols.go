package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type GateFuturesSymbol struct {
	Symbol           string
	Status           string
	TickSize         string
	BaseAsset        string
	QuantoMultiplier string
}

type GateFuturesSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewGateFuturesSymbolRepo(pool *pgxpool.Pool) *GateFuturesSymbolRepo {
	return &GateFuturesSymbolRepo{pool: pool}
}

func (r *GateFuturesSymbolRepo) DeleteAll(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM gate_futures_symbols`)
	return err
}

func (r *GateFuturesSymbolRepo) Upsert(ctx context.Context, symbols []GateFuturesSymbol) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, s := range symbols {
		_, err := tx.Exec(ctx, `
			INSERT INTO gate_futures_symbols (symbol, status, tick_size, base_asset, quanto_multiplier)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (symbol)
			DO UPDATE SET status = $2, tick_size = $3, base_asset = $4, quanto_multiplier = $5, updated_at = now()
		`, s.Symbol, s.Status, s.TickSize, s.BaseAsset, s.QuantoMultiplier)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (r *GateFuturesSymbolRepo) GetTrading(ctx context.Context, ignored []string) ([]GateFuturesSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, tick_size, base_asset, quanto_multiplier
		FROM gate_futures_symbols
		WHERE status = 'trading'
		  AND (base_asset IS NULL OR base_asset <> ALL(COALESCE($1::text[], '{}')))
	`, ignored)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []GateFuturesSymbol
	for rows.Next() {
		var s GateFuturesSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.TickSize, &s.BaseAsset, &s.QuantoMultiplier); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
