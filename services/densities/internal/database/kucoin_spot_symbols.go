package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type KucoinSpotSymbol struct {
	Symbol    string
	Status    string
	TickSize  string
	BaseAsset string
}

type KucoinSpotSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewKucoinSpotSymbolRepo(pool *pgxpool.Pool) *KucoinSpotSymbolRepo {
	return &KucoinSpotSymbolRepo{pool: pool}
}

func (r *KucoinSpotSymbolRepo) DeleteAll(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM kucoin_spot_symbols`)
	return err
}

func (r *KucoinSpotSymbolRepo) Upsert(ctx context.Context, symbols []KucoinSpotSymbol) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, s := range symbols {
		_, err := tx.Exec(ctx, `
			INSERT INTO kucoin_spot_symbols (symbol, status, tick_size, base_asset)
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

func (r *KucoinSpotSymbolRepo) GetTrading(ctx context.Context, ignored []string) ([]KucoinSpotSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, tick_size, base_asset
		FROM kucoin_spot_symbols
		WHERE status = 'trading'
		  AND (base_asset IS NULL OR base_asset <> ALL(COALESCE($1::text[], '{}')))
	`, ignored)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []KucoinSpotSymbol
	for rows.Next() {
		var s KucoinSpotSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.TickSize, &s.BaseAsset); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
