package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type KucoinFuturesSymbol struct {
	Symbol     string
	Status     string
	TickSize   string
	BaseAsset  string
	Multiplier string
}

type KucoinFuturesSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewKucoinFuturesSymbolRepo(pool *pgxpool.Pool) *KucoinFuturesSymbolRepo {
	return &KucoinFuturesSymbolRepo{pool: pool}
}

func (r *KucoinFuturesSymbolRepo) DeleteAll(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM kucoin_futures_symbols`)
	return err
}

func (r *KucoinFuturesSymbolRepo) Upsert(ctx context.Context, symbols []KucoinFuturesSymbol) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, s := range symbols {
		_, err := tx.Exec(ctx, `
			INSERT INTO kucoin_futures_symbols (symbol, status, tick_size, base_asset, multiplier)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (symbol)
			DO UPDATE SET status = $2, tick_size = $3, base_asset = $4, multiplier = $5, updated_at = now()
		`, s.Symbol, s.Status, s.TickSize, s.BaseAsset, s.Multiplier)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (r *KucoinFuturesSymbolRepo) GetTrading(ctx context.Context, ignored []string) ([]KucoinFuturesSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, tick_size, base_asset, multiplier
		FROM kucoin_futures_symbols
		WHERE status = 'Open'
		  AND (base_asset IS NULL OR base_asset <> ALL(COALESCE($1::text[], '{}')))
	`, ignored)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []KucoinFuturesSymbol
	for rows.Next() {
		var s KucoinFuturesSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.TickSize, &s.BaseAsset, &s.Multiplier); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
