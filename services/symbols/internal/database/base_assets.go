package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ExchangeMarket struct {
	Exchange   string
	MarketType string
}

type BaseAssetInfo struct {
	BaseAsset string
	Exchanges []ExchangeMarket
}

func GetBaseAssetsWithExchanges(ctx context.Context, pool *pgxpool.Pool) ([]BaseAssetInfo, error) {
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT base_asset, 'binance' AS exchange, 'spot' AS market_type FROM binance_spot_symbols WHERE status = 'TRADING'
		UNION ALL
		SELECT DISTINCT base_asset, 'binance', 'futures' FROM binance_futures_symbols WHERE status = 'TRADING'
		UNION ALL
		SELECT DISTINCT base_asset, 'bybit', 'spot' FROM bybit_spot_symbols WHERE status = 'Trading'
		UNION ALL
		SELECT DISTINCT base_asset, 'bybit', 'linear' FROM bybit_linear_symbols WHERE status = 'Trading'
		UNION ALL
		SELECT DISTINCT base_asset, 'bitget', 'spot' FROM bitget_spot_symbols WHERE status = 'online'
		UNION ALL
		SELECT DISTINCT base_asset, 'bitget', 'futures' FROM bitget_futures_symbols WHERE status = 'normal'
		UNION ALL
		SELECT DISTINCT base_asset, 'gate', 'spot' FROM gate_spot_symbols WHERE status = 'tradable'
		UNION ALL
		SELECT DISTINCT base_asset, 'gate', 'futures' FROM gate_futures_symbols WHERE status = 'trading'
		UNION ALL
		SELECT DISTINCT base_asset, 'aster', 'spot' FROM aster_spot_symbols WHERE status = 'TRADING'
		UNION ALL
		SELECT DISTINCT base_asset, 'aster', 'futures' FROM aster_futures_symbols WHERE status = 'TRADING'
		UNION ALL
		SELECT DISTINCT base_asset, 'kucoin', 'spot' FROM kucoin_spot_symbols WHERE status = 'trading'
		UNION ALL
		SELECT DISTINCT base_asset, 'kucoin', 'futures' FROM kucoin_futures_symbols WHERE status = 'Open'
		ORDER BY base_asset, exchange, market_type
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	grouped := make(map[string][]ExchangeMarket)
	var order []string

	for rows.Next() {
		var baseAsset, exchange, marketType string
		if err := rows.Scan(&baseAsset, &exchange, &marketType); err != nil {
			return nil, err
		}
		if _, exists := grouped[baseAsset]; !exists {
			order = append(order, baseAsset)
		}
		grouped[baseAsset] = append(grouped[baseAsset], ExchangeMarket{
			Exchange:   exchange,
			MarketType: marketType,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	result := make([]BaseAssetInfo, 0, len(order))
	for _, ba := range order {
		result = append(result, BaseAssetInfo{
			BaseAsset: ba,
			Exchanges: grouped[ba],
		})
	}
	return result, nil
}
