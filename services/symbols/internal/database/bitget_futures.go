package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type BitgetFuturesSymbol struct {
	Symbol    string
	Status    string
	BaseAsset string
	TickSize  string
}

type BitgetFuturesSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewBitgetFuturesSymbolRepo(pool *pgxpool.Pool) *BitgetFuturesSymbolRepo {
	return &BitgetFuturesSymbolRepo{pool: pool}
}

func (r *BitgetFuturesSymbolRepo) Upsert(ctx context.Context, symbols []BitgetFuturesSymbol) error {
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
		INSERT INTO bitget_futures_symbols (symbol, status, base_asset, tick_size)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::text[])
		ON CONFLICT (symbol)
		DO UPDATE SET status = EXCLUDED.status, base_asset = EXCLUDED.base_asset, tick_size = EXCLUDED.tick_size
		WHERE bitget_futures_symbols.status IS DISTINCT FROM EXCLUDED.status
		   OR bitget_futures_symbols.base_asset IS DISTINCT FROM EXCLUDED.base_asset
		   OR bitget_futures_symbols.tick_size IS DISTINCT FROM EXCLUDED.tick_size
	`, symbolArr, statusArr, baseAssetArr, tickSizeArr)
	return err
}

func (r *BitgetFuturesSymbolRepo) GetActive(ctx context.Context) ([]BitgetFuturesSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size
		FROM bitget_futures_symbols
		WHERE status = 'normal'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []BitgetFuturesSymbol
	for rows.Next() {
		var s BitgetFuturesSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func (r *BitgetFuturesSymbolRepo) GetAll(ctx context.Context) ([]BitgetFuturesSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size
		FROM bitget_futures_symbols
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []BitgetFuturesSymbol
	for rows.Next() {
		var s BitgetFuturesSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
