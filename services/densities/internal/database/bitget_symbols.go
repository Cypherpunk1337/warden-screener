package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type BitgetSymbol struct {
	Symbol    string
	Status    string
	TickSize  string
	BaseAsset string
}

type BitgetSymbolRepo struct {
	pool         *pgxpool.Pool
	table        string
	activeStatus string
}

func NewBitgetSymbolRepo(pool *pgxpool.Pool, marketType string) *BitgetSymbolRepo {
	var activeStatus string
	switch marketType {
	case "spot":
		activeStatus = "online"
	case "futures":
		activeStatus = "normal"
	}
	return &BitgetSymbolRepo{
		pool:         pool,
		table:        "bitget_" + marketType + "_symbols",
		activeStatus: activeStatus,
	}
}

func (r *BitgetSymbolRepo) DeleteAll(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM `+r.table)
	return err
}

func (r *BitgetSymbolRepo) Upsert(ctx context.Context, symbols []BitgetSymbol) error {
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

func (r *BitgetSymbolRepo) GetTrading(ctx context.Context, ignored []string) ([]BitgetSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, tick_size, base_asset
		FROM `+r.table+`
		WHERE status = $1
		  AND (base_asset IS NULL OR base_asset <> ALL(COALESCE($2::text[], '{}')))
	`, r.activeStatus, ignored)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []BitgetSymbol
	for rows.Next() {
		var s BitgetSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.TickSize, &s.BaseAsset); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
