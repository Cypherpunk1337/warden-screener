package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type AsterSymbol struct {
	Symbol    string
	Status    string
	TickSize  string
	BaseAsset string
}

type AsterSymbolRepo struct {
	pool  *pgxpool.Pool
	table string
}

func NewAsterSymbolRepo(pool *pgxpool.Pool, marketType string) *AsterSymbolRepo {
	return &AsterSymbolRepo{
		pool:  pool,
		table: "aster_" + marketType + "_symbols",
	}
}

func (r *AsterSymbolRepo) DeleteAll(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM `+r.table)
	return err
}

func (r *AsterSymbolRepo) Upsert(ctx context.Context, symbols []AsterSymbol) error {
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

func (r *AsterSymbolRepo) GetTrading(ctx context.Context, ignored []string) ([]AsterSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, tick_size, base_asset
		FROM `+r.table+`
		WHERE status = 'TRADING'
		  AND (base_asset IS NULL OR base_asset <> ALL(COALESCE($1::text[], '{}')))
	`, ignored)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []AsterSymbol
	for rows.Next() {
		var s AsterSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.TickSize, &s.BaseAsset); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
