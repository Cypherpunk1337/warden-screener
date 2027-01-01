package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type GateSpotSymbol struct {
	Symbol    string
	Status    string
	TickSize  string
	BaseAsset string
}

type GateSpotSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewGateSpotSymbolRepo(pool *pgxpool.Pool) *GateSpotSymbolRepo {
	return &GateSpotSymbolRepo{pool: pool}
}

func (r *GateSpotSymbolRepo) DeleteAll(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM gate_spot_symbols`)
	return err
}

func (r *GateSpotSymbolRepo) Upsert(ctx context.Context, symbols []GateSpotSymbol) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, s := range symbols {
		_, err := tx.Exec(ctx, `
			INSERT INTO gate_spot_symbols (symbol, status, tick_size, base_asset)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (symbol)
			DO UPDATE SET status = $2, tick_size = $3, base_asset = $4, updated_at = now()
		`, s.Symbol, s.Status, s.TickSize, s.BaseAsset)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (r *GateSpotSymbolRepo) GetTrading(ctx context.Context, ignored []string) ([]GateSpotSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, tick_size, base_asset
		FROM gate_spot_symbols
		WHERE status = 'tradable'
		  AND (base_asset IS NULL OR base_asset <> ALL(COALESCE($1::text[], '{}')))
	`, ignored)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []GateSpotSymbol
	for rows.Next() {
		var s GateSpotSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.TickSize, &s.BaseAsset); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
