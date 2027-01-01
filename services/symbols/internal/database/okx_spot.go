package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type OkxSpotSymbol struct {
	Symbol    string
	Status    string
	BaseAsset string
	TickSize  string
}

type OkxSpotSymbolRepo struct {
	pool *pgxpool.Pool
}

func NewOkxSpotSymbolRepo(pool *pgxpool.Pool) *OkxSpotSymbolRepo {
	return &OkxSpotSymbolRepo{pool: pool}
}

func (r *OkxSpotSymbolRepo) Upsert(ctx context.Context, symbols []OkxSpotSymbol) error {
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
		INSERT INTO okx_spot_symbols (symbol, status, base_asset, tick_size)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::text[])
		ON CONFLICT (symbol)
		DO UPDATE SET status = EXCLUDED.status, base_asset = EXCLUDED.base_asset, tick_size = EXCLUDED.tick_size
		WHERE okx_spot_symbols.status IS DISTINCT FROM EXCLUDED.status
		   OR okx_spot_symbols.base_asset IS DISTINCT FROM EXCLUDED.base_asset
		   OR okx_spot_symbols.tick_size IS DISTINCT FROM EXCLUDED.tick_size
	`, symbolArr, statusArr, baseAssetArr, tickSizeArr)
	return err
}

func (r *OkxSpotSymbolRepo) GetActive(ctx context.Context) ([]OkxSpotSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size
		FROM okx_spot_symbols
		WHERE status = 'live'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []OkxSpotSymbol
	for rows.Next() {
		var s OkxSpotSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func (r *OkxSpotSymbolRepo) GetAll(ctx context.Context) ([]OkxSpotSymbol, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol, status, base_asset, tick_size
		FROM okx_spot_symbols
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []OkxSpotSymbol
	for rows.Next() {
		var s OkxSpotSymbol
		if err := rows.Scan(&s.Symbol, &s.Status, &s.BaseAsset, &s.TickSize); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
