package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

func GetFuturesBaseAssets(ctx context.Context, pool *pgxpool.Pool) (map[string]bool, error) {
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT base_asset FROM binance_futures_symbols WHERE status = 'TRADING'
		UNION
		SELECT DISTINCT base_asset FROM bybit_linear_symbols WHERE status = 'Trading'
		UNION
		SELECT DISTINCT base_asset FROM bitget_futures_symbols WHERE status = 'normal'
		UNION
		SELECT DISTINCT base_asset FROM gate_futures_symbols WHERE status = 'trading'
		UNION
		SELECT DISTINCT base_asset FROM aster_futures_symbols WHERE status = 'TRADING'
		UNION
		SELECT DISTINCT base_asset FROM kucoin_futures_symbols WHERE status = 'Open'
		UNION
		SELECT DISTINCT base_asset FROM okx_swap_symbols WHERE status = 'live'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]bool)
	for rows.Next() {
		var baseAsset string
		if err := rows.Scan(&baseAsset); err != nil {
			return nil, err
		}
		result[baseAsset] = true
	}
	return result, rows.Err()
}
