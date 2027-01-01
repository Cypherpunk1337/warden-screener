package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type BinanceSpotSymbol struct {
	Symbol    string
	Status    string
	BaseAsset string
	TickSize  string
}

type BinanceSpotSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewBinanceSpotSymbolRepo(pool *pgxpool.Pool) *BinanceSpotSymbolRepo {
	return &BinanceSpotSymbolRepo{pool: pool}
}

func (r *BinanceSpotSymbolRepo) Upsert(ctx context.Context, symbols []BinanceSpotSymbol) error {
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
		INSERT INTO binance_spot_symbols (symbol, status, base_asset, tick_size)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::text[])
		ON CONFLICT (symbol)
		DO UPDATE SET status = EXCLUDED.status, base_asset = EXCLUDED.base_asset, tick_size = EXCLUDED.tick_size
		WHERE binance_spot_symbols.status IS DISTINCT FROM EXCLUDED.status
		   OR binance_spot_symbols.base_asset IS DISTINCT FROM EXCLUDED.base_asset
		   OR binance_spot_symbols.tick_size IS DISTINCT FROM EXCLUDED.tick_size
	`, symbolArr, statusArr, baseAssetArr, tickSizeArr)
	return err
}

func (r *BinanceSpotSymbolRepo) GetActive(ctx context.Context) ([]BinanceSpotSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size
		FROM binance_spot_symbols
		WHERE status = 'TRADING'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []BinanceSpotSymbol
	for rows.Next() {
		var s BinanceSpotSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func (r *BinanceSpotSymbolRepo) GetAll(ctx context.Context) ([]BinanceSpotSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size
		FROM binance_spot_symbols
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []BinanceSpotSymbol
	for rows.Next() {
		var s BinanceSpotSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
