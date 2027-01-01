package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type AsterFuturesSymbol struct {
	Symbol    string
	Status    string
	BaseAsset string
	TickSize  string
}

type AsterFuturesSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewAsterFuturesSymbolRepo(pool *pgxpool.Pool) *AsterFuturesSymbolRepo {
	return &AsterFuturesSymbolRepo{pool: pool}
}

func (r *AsterFuturesSymbolRepo) Upsert(ctx context.Context, symbols []AsterFuturesSymbol) error {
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
		INSERT INTO aster_futures_symbols (symbol, status, base_asset, tick_size)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::text[])
		ON CONFLICT (symbol)
		DO UPDATE SET status = EXCLUDED.status, base_asset = EXCLUDED.base_asset, tick_size = EXCLUDED.tick_size
		WHERE aster_futures_symbols.status IS DISTINCT FROM EXCLUDED.status
		   OR aster_futures_symbols.base_asset IS DISTINCT FROM EXCLUDED.base_asset
		   OR aster_futures_symbols.tick_size IS DISTINCT FROM EXCLUDED.tick_size
	`, symbolArr, statusArr, baseAssetArr, tickSizeArr)
	return err
}

func (r *AsterFuturesSymbolRepo) GetActive(ctx context.Context) ([]AsterFuturesSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size
		FROM aster_futures_symbols
		WHERE status = 'TRADING'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []AsterFuturesSymbol
	for rows.Next() {
		var s AsterFuturesSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func (r *AsterFuturesSymbolRepo) GetAll(ctx context.Context) ([]AsterFuturesSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size
		FROM aster_futures_symbols
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []AsterFuturesSymbol
	for rows.Next() {
		var s AsterFuturesSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
