package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type BybitSymbol struct {
	Symbol    string
	Status    string
	TickSize  string
	BaseAsset string
}

type BybitSymbolRepo struct {
	pool  *pgxpool.Pool
	table string
}

func NewBybitSymbolRepo(pool *pgxpool.Pool, marketType string) *BybitSymbolRepo {
	return &BybitSymbolRepo{
		pool:  pool,
		table: "bybit_" + marketType + "_symbols",
	}
}

func (r *BybitSymbolRepo) DeleteAll(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM `+r.table)
	return err
}

func (r *BybitSymbolRepo) Upsert(ctx context.Context, symbols []BybitSymbol) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, s := range symbols {
		_, err := tx.Exec(ctx, `
			INSERT INTO `+r.table+` (symbol, status, tick_size, base_asset)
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

func (r *BybitSymbolRepo) GetTrading(ctx context.Context, ignored []string) ([]BybitSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, tick_size, base_asset
		FROM `+r.table+`
		WHERE status = 'Trading'
		  AND (base_asset IS NULL OR base_asset <> ALL(COALESCE($1::text[], '{}')))
	`, ignored)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []BybitSymbol
	for rows.Next() {
		var s BybitSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.TickSize, &s.BaseAsset); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
