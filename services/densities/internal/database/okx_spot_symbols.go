package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type OkxSpotSymbol struct {
	Symbol    string
	Status    string
	TickSize  string
	BaseAsset string
}

type OkxSpotSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewOkxSpotSymbolRepo(pool *pgxpool.Pool) *OkxSpotSymbolRepo {
	return &OkxSpotSymbolRepo{pool: pool}
}

func (r *OkxSpotSymbolRepo) DeleteAll(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM okx_spot_symbols`)
	return err
}

func (r *OkxSpotSymbolRepo) Upsert(ctx context.Context, symbols []OkxSpotSymbol) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, s := range symbols {
		_, err := tx.Exec(ctx, `
			INSERT INTO okx_spot_symbols (symbol, status, tick_size, base_asset)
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

func (r *OkxSpotSymbolRepo) GetTrading(ctx context.Context, ignored []string) ([]OkxSpotSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, tick_size, base_asset
		FROM okx_spot_symbols
		WHERE status = 'live'
		  AND (base_asset IS NULL OR base_asset <> ALL(COALESCE($1::text[], '{}')))
	`, ignored)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []OkxSpotSymbol
	for rows.Next() {
		var s OkxSpotSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.TickSize, &s.BaseAsset); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
