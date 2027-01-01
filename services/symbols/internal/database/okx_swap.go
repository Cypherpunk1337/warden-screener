package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type OkxSwapSymbol struct {
	Symbol     string
	Status     string
	BaseAsset  string
	TickSize   string
	Multiplier string
}

type OkxSwapSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewOkxSwapSymbolRepo(pool *pgxpool.Pool) *OkxSwapSymbolRepo {
	return &OkxSwapSymbolRepo{pool: pool}
}

func (r *OkxSwapSymbolRepo) Upsert(ctx context.Context, symbols []OkxSwapSymbol) error {
	symbolArr := make([]string, len(symbols))
	statusArr := make([]string, len(symbols))
	baseAssetArr := make([]string, len(symbols))
	tickSizeArr := make([]string, len(symbols))
	multiplierArr := make([]string, len(symbols))

	for i, s := range symbols {
		symbolArr[i] = s.Symbol
		statusArr[i] = s.Status
		baseAssetArr[i] = s.BaseAsset
		tickSizeArr[i] = s.TickSize
		multiplierArr[i] = s.Multiplier
	}

	_, err := r.pool.Exec(ctx, `
		INSERT INTO okx_swap_symbols (symbol, status, base_asset, tick_size, multiplier)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::text[])
		ON CONFLICT (symbol)
		DO UPDATE SET status = EXCLUDED.status, base_asset = EXCLUDED.base_asset, tick_size = EXCLUDED.tick_size, multiplier = EXCLUDED.multiplier
		WHERE okx_swap_symbols.status IS DISTINCT FROM EXCLUDED.status
		   OR okx_swap_symbols.base_asset IS DISTINCT FROM EXCLUDED.base_asset
		   OR okx_swap_symbols.tick_size IS DISTINCT FROM EXCLUDED.tick_size
		   OR okx_swap_symbols.multiplier IS DISTINCT FROM EXCLUDED.multiplier
	`, symbolArr, statusArr, baseAssetArr, tickSizeArr, multiplierArr)
	return err
}

func (r *OkxSwapSymbolRepo) GetActive(ctx context.Context) ([]OkxSwapSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size, multiplier
		FROM okx_swap_symbols
		WHERE status = 'live'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []OkxSwapSymbol
	for rows.Next() {
		var s OkxSwapSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize, &s.Multiplier); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func (r *OkxSwapSymbolRepo) GetAll(ctx context.Context) ([]OkxSwapSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size, multiplier
		FROM okx_swap_symbols
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []OkxSwapSymbol
	for rows.Next() {
		var s OkxSwapSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize, &s.Multiplier); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
