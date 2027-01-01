package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type BybitLinearSymbol struct {
	Symbol    string
	Status    string
	BaseAsset string
	TickSize  string
}

type BybitLinearSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewBybitLinearSymbolRepo(pool *pgxpool.Pool) *BybitLinearSymbolRepo {
	return &BybitLinearSymbolRepo{pool: pool}
}

func (r *BybitLinearSymbolRepo) Upsert(ctx context.Context, symbols []BybitLinearSymbol) error {
	symbolArr := make([]string, len(symbols))
	statusArr := make([]string, len(symbols))
	baseAssetArr := make([]string, len(symbols))
	tickSizeArr := make([]string, len(symbols))

	for i, s := range symbols {
		symbolArr[i] = s.Symbol
		statusArr[i] = s.Status
		baseAssetArr[i] = s.BaseAsset
		tickSizeArr[i] = s.TickSize
	}

	_, err := r.pool.Exec(ctx, `
		INSERT INTO bybit_linear_symbols (symbol, status, base_asset, tick_size)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::text[])
		ON CONFLICT (symbol)
		DO UPDATE SET status = EXCLUDED.status, base_asset = EXCLUDED.base_asset, tick_size = EXCLUDED.tick_size
		WHERE bybit_linear_symbols.status IS DISTINCT FROM EXCLUDED.status
		   OR bybit_linear_symbols.base_asset IS DISTINCT FROM EXCLUDED.base_asset
		   OR bybit_linear_symbols.tick_size IS DISTINCT FROM EXCLUDED.tick_size
	`, symbolArr, statusArr, baseAssetArr, tickSizeArr)
	return err
}

func (r *BybitLinearSymbolRepo) GetActive(ctx context.Context) ([]BybitLinearSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size
		FROM bybit_linear_symbols
		WHERE status = 'Trading'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []BybitLinearSymbol
	for rows.Next() {
		var s BybitLinearSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func (r *BybitLinearSymbolRepo) GetAll(ctx context.Context) ([]BybitLinearSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size
		FROM bybit_linear_symbols
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []BybitLinearSymbol
	for rows.Next() {
		var s BybitLinearSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
