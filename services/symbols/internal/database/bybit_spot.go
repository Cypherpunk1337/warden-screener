package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type BybitSpotSymbol struct {
	Symbol    string
	Status    string
	BaseAsset string
	TickSize  string
}

type BybitSpotSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewBybitSpotSymbolRepo(pool *pgxpool.Pool) *BybitSpotSymbolRepo {
	return &BybitSpotSymbolRepo{pool: pool}
}

func (r *BybitSpotSymbolRepo) Upsert(ctx context.Context, symbols []BybitSpotSymbol) error {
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
		INSERT INTO bybit_spot_symbols (symbol, status, base_asset, tick_size)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::text[])
		ON CONFLICT (symbol)
		DO UPDATE SET status = EXCLUDED.status, base_asset = EXCLUDED.base_asset, tick_size = EXCLUDED.tick_size
		WHERE bybit_spot_symbols.status IS DISTINCT FROM EXCLUDED.status
		   OR bybit_spot_symbols.base_asset IS DISTINCT FROM EXCLUDED.base_asset
		   OR bybit_spot_symbols.tick_size IS DISTINCT FROM EXCLUDED.tick_size
	`, symbolArr, statusArr, baseAssetArr, tickSizeArr)
	return err
}

func (r *BybitSpotSymbolRepo) GetActive(ctx context.Context) ([]BybitSpotSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size
		FROM bybit_spot_symbols
		WHERE status = 'Trading'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []BybitSpotSymbol
	for rows.Next() {
		var s BybitSpotSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func (r *BybitSpotSymbolRepo) GetAll(ctx context.Context) ([]BybitSpotSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size
		FROM bybit_spot_symbols
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []BybitSpotSymbol
	for rows.Next() {
		var s BybitSpotSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
