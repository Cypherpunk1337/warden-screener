package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type KucoinFuturesSymbol struct {
	Symbol     string
	Status     string
	BaseAsset  string
	TickSize   string
	Multiplier string
}

type KucoinFuturesSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewKucoinFuturesSymbolRepo(pool *pgxpool.Pool) *KucoinFuturesSymbolRepo {
	return &KucoinFuturesSymbolRepo{pool: pool}
}

func (r *KucoinFuturesSymbolRepo) Upsert(ctx context.Context, symbols []KucoinFuturesSymbol) error {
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
		INSERT INTO kucoin_futures_symbols (symbol, status, base_asset, tick_size, multiplier)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::text[])
		ON CONFLICT (symbol)
		DO UPDATE SET status = EXCLUDED.status, base_asset = EXCLUDED.base_asset, tick_size = EXCLUDED.tick_size, multiplier = EXCLUDED.multiplier
		WHERE kucoin_futures_symbols.status IS DISTINCT FROM EXCLUDED.status
		   OR kucoin_futures_symbols.base_asset IS DISTINCT FROM EXCLUDED.base_asset
		   OR kucoin_futures_symbols.tick_size IS DISTINCT FROM EXCLUDED.tick_size
		   OR kucoin_futures_symbols.multiplier IS DISTINCT FROM EXCLUDED.multiplier
	`, symbolArr, statusArr, baseAssetArr, tickSizeArr, multiplierArr)
	return err
}

func (r *KucoinFuturesSymbolRepo) GetActive(ctx context.Context) ([]KucoinFuturesSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size, multiplier
		FROM kucoin_futures_symbols
		WHERE status = 'Open'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []KucoinFuturesSymbol
	for rows.Next() {
		var s KucoinFuturesSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize, &s.Multiplier); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func (r *KucoinFuturesSymbolRepo) GetAll(ctx context.Context) ([]KucoinFuturesSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size, multiplier
		FROM kucoin_futures_symbols
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []KucoinFuturesSymbol
	for rows.Next() {
		var s KucoinFuturesSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize, &s.Multiplier); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
