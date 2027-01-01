package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type GateFuturesSymbol struct {
	Symbol           string
	Status           string
	BaseAsset        string
	TickSize         string
	QuantoMultiplier string
}

type GateFuturesSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewGateFuturesSymbolRepo(pool *pgxpool.Pool) *GateFuturesSymbolRepo {
	return &GateFuturesSymbolRepo{pool: pool}
}

func (r *GateFuturesSymbolRepo) Upsert(ctx context.Context, symbols []GateFuturesSymbol) error {
	symbolArr := make([]string, len(symbols))
	statusArr := make([]string, len(symbols))
	baseAssetArr := make([]string, len(symbols))
	tickSizeArr := make([]string, len(symbols))
	quantoArr := make([]string, len(symbols))

	for i, s := range symbols {
		symbolArr[i] = s.Symbol
		statusArr[i] = s.Status
		baseAssetArr[i] = s.BaseAsset
		tickSizeArr[i] = s.TickSize
		quantoArr[i] = s.QuantoMultiplier
	}

	_, err := r.pool.Exec(ctx, `
		INSERT INTO gate_futures_symbols (symbol, status, base_asset, tick_size, quanto_multiplier)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::text[])
		ON CONFLICT (symbol)
		DO UPDATE SET status = EXCLUDED.status, base_asset = EXCLUDED.base_asset, tick_size = EXCLUDED.tick_size, quanto_multiplier = EXCLUDED.quanto_multiplier
		WHERE gate_futures_symbols.status IS DISTINCT FROM EXCLUDED.status
		   OR gate_futures_symbols.base_asset IS DISTINCT FROM EXCLUDED.base_asset
		   OR gate_futures_symbols.tick_size IS DISTINCT FROM EXCLUDED.tick_size
		   OR gate_futures_symbols.quanto_multiplier IS DISTINCT FROM EXCLUDED.quanto_multiplier
	`, symbolArr, statusArr, baseAssetArr, tickSizeArr, quantoArr)
	return err
}

func (r *GateFuturesSymbolRepo) GetActive(ctx context.Context) ([]GateFuturesSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size, quanto_multiplier
		FROM gate_futures_symbols
		WHERE status = 'trading'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []GateFuturesSymbol
	for rows.Next() {
		var s GateFuturesSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize, &s.QuantoMultiplier); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func (r *GateFuturesSymbolRepo) GetAll(ctx context.Context) ([]GateFuturesSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size, quanto_multiplier
		FROM gate_futures_symbols
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []GateFuturesSymbol
	for rows.Next() {
		var s GateFuturesSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize, &s.QuantoMultiplier); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
