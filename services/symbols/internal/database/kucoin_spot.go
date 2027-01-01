package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type KucoinSpotSymbol struct {
	Symbol    string
	Status    string
	BaseAsset string
	TickSize  string
}

type KucoinSpotSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewKucoinSpotSymbolRepo(pool *pgxpool.Pool) *KucoinSpotSymbolRepo {
	return &KucoinSpotSymbolRepo{pool: pool}
}

func (r *KucoinSpotSymbolRepo) Upsert(ctx context.Context, symbols []KucoinSpotSymbol) error {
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
		INSERT INTO kucoin_spot_symbols (symbol, status, base_asset, tick_size)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::text[])
		ON CONFLICT (symbol)
		DO UPDATE SET status = EXCLUDED.status, base_asset = EXCLUDED.base_asset, tick_size = EXCLUDED.tick_size
		WHERE kucoin_spot_symbols.status IS DISTINCT FROM EXCLUDED.status
		   OR kucoin_spot_symbols.base_asset IS DISTINCT FROM EXCLUDED.base_asset
		   OR kucoin_spot_symbols.tick_size IS DISTINCT FROM EXCLUDED.tick_size
	`, symbolArr, statusArr, baseAssetArr, tickSizeArr)
	return err
}

func (r *KucoinSpotSymbolRepo) GetActive(ctx context.Context) ([]KucoinSpotSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size
		FROM kucoin_spot_symbols
		WHERE status = 'trading'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []KucoinSpotSymbol
	for rows.Next() {
		var s KucoinSpotSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func (r *KucoinSpotSymbolRepo) GetAll(ctx context.Context) ([]KucoinSpotSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size
		FROM kucoin_spot_symbols
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []KucoinSpotSymbol
	for rows.Next() {
		var s KucoinSpotSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
