package database

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type ClusterLevelRow struct {
	Price      float64 `json:"price"`
	VolumeUSDT float64 `json:"volume_usdt"`
}

type ClusterRow struct {
	Exchange        string
	MarketType      string
	ClusterID       string
	Symbol          string
	BaseAsset       string
	Side            string
	Price           float64
	PriceFrom       float64
	PriceTo         float64
	VolumeUSDT      float64
	AvgLevelUSDT    float64
	SizeClass       string
	Levels          []ClusterLevelRow
	FirstSeenAt     time.Time
	LastSeenAt      time.Time
	MidPrice        float64
	DistancePercent float64
}

func (r *DensityRepo) ApplyClusterBatch(ctx context.Context, exchange, marketType string, upserts []ClusterRow, deleteIDs []string) error {
	if len(upserts) == 0 && len(deleteIDs) == 0 {
		return nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin cluster batch: %w", err)
	}
	defer tx.Rollback(ctx)

	if len(deleteIDs) > 0 {
		if _, err := tx.Exec(ctx, `
			DELETE FROM density_clusters
			WHERE exchange = $1 AND market_type = $2 AND cluster_id = ANY($3::text[])
		`, exchange, marketType, deleteIDs); err != nil {
			return fmt.Errorf("delete clusters batch: %w", err)
		}
	}

	if len(upserts) > 0 {
		n := len(upserts)
		ids, symbols, assets, sides, classes := make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n)
		prices, froms, tos, volumes, avgs, mids, dists := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
		levels := make([]string, n)
		firstSeen, lastSeen := make([]time.Time, n), make([]time.Time, n)
		for i, c := range upserts {
			raw, err := json.Marshal(c.Levels)
			if err != nil {
				return fmt.Errorf("marshal cluster levels: %w", err)
			}
			ids[i], symbols[i], assets[i], sides[i], classes[i] = c.ClusterID, c.Symbol, c.BaseAsset, c.Side, c.SizeClass
			prices[i], froms[i], tos[i], volumes[i], avgs[i], mids[i], dists[i] = c.Price, c.PriceFrom, c.PriceTo, c.VolumeUSDT, c.AvgLevelUSDT, c.MidPrice, c.DistancePercent
			levels[i] = string(raw)
			firstSeen[i], lastSeen[i] = c.FirstSeenAt, c.LastSeenAt
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO density_clusters (
				exchange, market_type, cluster_id, symbol, base_asset, side,
				price, price_from, price_to, volume_usdt, avg_level_usdt, size_class,
				levels, first_seen_at, last_seen_at, mid_price, distance_percent
			)
			SELECT $1, $2, t.cluster_id, t.symbol, t.base_asset, t.side,
				t.price, t.price_from, t.price_to, t.volume_usdt, t.avg_level_usdt, t.size_class,
				t.levels::jsonb, t.first_seen_at, t.last_seen_at, t.mid_price, t.distance_percent
			FROM unnest(
				$3::text[], $4::text[], $5::text[], $6::text[],
				$7::numeric[], $8::numeric[], $9::numeric[], $10::numeric[], $11::numeric[], $12::text[],
				$13::text[], $14::timestamptz[], $15::timestamptz[], $16::numeric[], $17::numeric[]
			) AS t(cluster_id, symbol, base_asset, side,
				price, price_from, price_to, volume_usdt, avg_level_usdt, size_class,
				levels, first_seen_at, last_seen_at, mid_price, distance_percent)
			ON CONFLICT (exchange, market_type, cluster_id) DO UPDATE SET
				base_asset = EXCLUDED.base_asset,
				price = EXCLUDED.price,
				price_from = EXCLUDED.price_from,
				price_to = EXCLUDED.price_to,
				volume_usdt = EXCLUDED.volume_usdt,
				avg_level_usdt = EXCLUDED.avg_level_usdt,
				size_class = EXCLUDED.size_class,
				levels = EXCLUDED.levels,
				first_seen_at = LEAST(density_clusters.first_seen_at, EXCLUDED.first_seen_at),
				last_seen_at = EXCLUDED.last_seen_at,
				mid_price = EXCLUDED.mid_price,
				distance_percent = EXCLUDED.distance_percent,
				updated_at = now()
		`, exchange, marketType, ids, symbols, assets, sides,
			prices, froms, tos, volumes, avgs, classes,
			levels, firstSeen, lastSeen, mids, dists); err != nil {
			return fmt.Errorf("upsert clusters batch: %w", err)
		}
	}
	return tx.Commit(ctx)
}

const clusterSelectColumns = `exchange, market_type, cluster_id, symbol, base_asset, side,
	price, price_from, price_to, volume_usdt, avg_level_usdt, size_class,
	levels, first_seen_at, last_seen_at, mid_price, distance_percent`

func (r *DensityRepo) queryClusters(ctx context.Context, query string, args ...any) ([]ClusterRow, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []ClusterRow
	for rows.Next() {
		var c ClusterRow
		var raw []byte
		if err := rows.Scan(
			&c.Exchange, &c.MarketType, &c.ClusterID, &c.Symbol, &c.BaseAsset, &c.Side,
			&c.Price, &c.PriceFrom, &c.PriceTo, &c.VolumeUSDT, &c.AvgLevelUSDT, &c.SizeClass,
			&raw, &c.FirstSeenAt, &c.LastSeenAt, &c.MidPrice, &c.DistancePercent,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &c.Levels); err != nil {
			return nil, fmt.Errorf("unmarshal cluster levels: %w", err)
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

func (r *DensityRepo) GetClustersFiltered(ctx context.Context, filters []DensityFilter, maxDistancePercent float64) ([]ClusterRow, error) {
	var conditions []string
	var args []any
	if len(filters) > 0 {
		var parts []string
		for _, f := range filters {
			n := len(args)
			parts = append(parts, fmt.Sprintf("(exchange = $%d AND market_type = $%d)", n+1, n+2))
			args = append(args, f.Exchange, f.MarketType)
		}
		conditions = append(conditions, "("+strings.Join(parts, " OR ")+")")
	}
	if maxDistancePercent > 0 {
		args = append(args, maxDistancePercent)
		conditions = append(conditions, fmt.Sprintf("abs(distance_percent) <= $%d", len(args)))
	}
	query := "SELECT " + clusterSelectColumns + " FROM density_clusters"
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	return r.queryClusters(ctx, query, args...)
}

func (r *DensityRepo) GetClustersByExchangeMarket(ctx context.Context, exchange, marketType string) ([]ClusterRow, error) {
	return r.queryClusters(ctx, "SELECT "+clusterSelectColumns+" FROM density_clusters WHERE exchange = $1 AND market_type = $2", exchange, marketType)
}
