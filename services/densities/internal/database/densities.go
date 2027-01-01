package database

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type DensityRow struct {
	ID              int
	Exchange        string
	MarketType      string
	Symbol          string
	Side            string
	Price           float64
	VolumeUSDT      float64
	State           string
	BaseAsset       string
	BaseSize        float64
	SizeClass       string
	AvgLevelUSDT    float64
	Crossed1xAt     time.Time
	Crossed2xAt     *time.Time
	Crossed3xAt     *time.Time
	Crossed4xAt     *time.Time
	Crossed5xAt     *time.Time
	Crossed6xAt     *time.Time
	Crossed7xAt     *time.Time
	Crossed8xAt     *time.Time
	Crossed9xAt     *time.Time
	Crossed10xAt    *time.Time
	LastSeenAt      time.Time
	MidPrice        float64
	DistancePercent float64
}

type DensityFilter struct {
	Exchange   string `json:"exchange"`
	MarketType string `json:"market_type"`
}

type DensityRepo struct {
	pool *pgxpool.Pool
}

func NewDensityRepo(pool *pgxpool.Pool) *DensityRepo {
	return &DensityRepo{pool: pool}
}

func (r *DensityRepo) ApplyBatch(ctx context.Context, exchange, marketType string, upserts []DensityRow, deleteSymbols, deleteSides []string, deletePrices []float64) error {
	if len(upserts) == 0 && len(deleteSymbols) == 0 {
		return nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin density batch: %w", err)
	}
	defer tx.Rollback(ctx)

	if len(deleteSymbols) > 0 {
		if _, err := tx.Exec(ctx, `
			DELETE FROM densities d
			USING unnest($3::text[], $4::text[], $5::numeric[]) AS t(symbol, side, price)
			WHERE d.exchange = $1 AND d.market_type = $2
			  AND d.symbol = t.symbol AND d.side = t.side AND d.price = t.price
		`, exchange, marketType, deleteSymbols, deleteSides, deletePrices); err != nil {
			return fmt.Errorf("delete densities batch: %w", err)
		}
	}

	if len(upserts) > 0 {
		n := len(upserts)
		symbols, sides, states, baseAssets := make([]string, n), make([]string, n), make([]string, n), make([]string, n)
		prices, volumes, baseSizes := make([]float64, n), make([]float64, n), make([]float64, n)
		sizeClasses, avgLevels := make([]string, n), make([]float64, n)
		midPrices, distances := make([]float64, n), make([]float64, n)
		crossed1, lastSeen := make([]time.Time, n), make([]time.Time, n)
		crossed := make([][]*time.Time, 9)
		for i := range crossed {
			crossed[i] = make([]*time.Time, n)
		}
		for i, d := range upserts {
			symbols[i], sides[i], states[i], baseAssets[i] = d.Symbol, d.Side, d.State, d.BaseAsset
			prices[i], volumes[i], baseSizes[i] = d.Price, d.VolumeUSDT, d.BaseSize
			sizeClasses[i], avgLevels[i] = d.SizeClass, d.AvgLevelUSDT
			midPrices[i], distances[i] = d.MidPrice, d.DistancePercent
			crossed1[i], lastSeen[i] = d.Crossed1xAt, d.LastSeenAt
			crossed[0][i], crossed[1][i], crossed[2][i] = d.Crossed2xAt, d.Crossed3xAt, d.Crossed4xAt
			crossed[3][i], crossed[4][i], crossed[5][i] = d.Crossed5xAt, d.Crossed6xAt, d.Crossed7xAt
			crossed[6][i], crossed[7][i], crossed[8][i] = d.Crossed8xAt, d.Crossed9xAt, d.Crossed10xAt
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO densities (
				exchange, market_type, symbol, side, price, volume_usdt, state,
				base_asset, base_size, crossed_1x_at,
				crossed_2x_at, crossed_3x_at, crossed_4x_at, crossed_5x_at,
				crossed_6x_at, crossed_7x_at, crossed_8x_at, crossed_9x_at,
				crossed_10x_at, last_seen_at, mid_price, distance_percent,
				size_class, avg_level_usdt
			)
			SELECT $1, $2, t.symbol, t.side, t.price, t.volume_usdt, t.state,
				t.base_asset, t.base_size, t.crossed_1x_at,
				t.crossed_2x_at, t.crossed_3x_at, t.crossed_4x_at, t.crossed_5x_at,
				t.crossed_6x_at, t.crossed_7x_at, t.crossed_8x_at, t.crossed_9x_at,
				t.crossed_10x_at, t.last_seen_at, t.mid_price, t.distance_percent,
				t.size_class, t.avg_level_usdt
			FROM unnest(
				$3::text[], $4::text[], $5::numeric[], $6::numeric[], $7::text[],
				$8::text[], $9::numeric[], $10::timestamptz[],
				$11::timestamptz[], $12::timestamptz[], $13::timestamptz[], $14::timestamptz[],
				$15::timestamptz[], $16::timestamptz[], $17::timestamptz[], $18::timestamptz[],
				$19::timestamptz[], $20::timestamptz[], $21::numeric[], $22::numeric[],
				$23::text[], $24::numeric[]
			) AS t(symbol, side, price, volume_usdt, state,
				base_asset, base_size, crossed_1x_at,
				crossed_2x_at, crossed_3x_at, crossed_4x_at, crossed_5x_at,
				crossed_6x_at, crossed_7x_at, crossed_8x_at, crossed_9x_at,
				crossed_10x_at, last_seen_at, mid_price, distance_percent,
				size_class, avg_level_usdt)
			ON CONFLICT (exchange, market_type, symbol, side, price) DO UPDATE SET
				volume_usdt = EXCLUDED.volume_usdt,
				state = EXCLUDED.state,
				base_asset = EXCLUDED.base_asset,
				base_size = EXCLUDED.base_size,
				crossed_2x_at  = COALESCE(densities.crossed_2x_at,  EXCLUDED.crossed_2x_at),
				crossed_3x_at  = COALESCE(densities.crossed_3x_at,  EXCLUDED.crossed_3x_at),
				crossed_4x_at  = COALESCE(densities.crossed_4x_at,  EXCLUDED.crossed_4x_at),
				crossed_5x_at  = COALESCE(densities.crossed_5x_at,  EXCLUDED.crossed_5x_at),
				crossed_6x_at  = COALESCE(densities.crossed_6x_at,  EXCLUDED.crossed_6x_at),
				crossed_7x_at  = COALESCE(densities.crossed_7x_at,  EXCLUDED.crossed_7x_at),
				crossed_8x_at  = COALESCE(densities.crossed_8x_at,  EXCLUDED.crossed_8x_at),
				crossed_9x_at  = COALESCE(densities.crossed_9x_at,  EXCLUDED.crossed_9x_at),
				crossed_10x_at = COALESCE(densities.crossed_10x_at, EXCLUDED.crossed_10x_at),
				last_seen_at = EXCLUDED.last_seen_at,
				mid_price = EXCLUDED.mid_price,
				distance_percent = EXCLUDED.distance_percent,
				size_class = EXCLUDED.size_class,
				avg_level_usdt = EXCLUDED.avg_level_usdt,
				updated_at = now()
		`, exchange, marketType, symbols, sides, prices, volumes, states,
			baseAssets, baseSizes, crossed1,
			crossed[0], crossed[1], crossed[2], crossed[3],
			crossed[4], crossed[5], crossed[6], crossed[7],
			crossed[8], lastSeen, midPrices, distances,
			sizeClasses, avgLevels); err != nil {
			return fmt.Errorf("upsert densities batch: %w", err)
		}
	}

	return tx.Commit(ctx)
}

const densitySelectColumns = `id, exchange, market_type, symbol, side, price, volume_usdt, state, base_asset, base_size,
	crossed_1x_at, crossed_2x_at, crossed_3x_at, crossed_4x_at, crossed_5x_at,
	crossed_6x_at, crossed_7x_at, crossed_8x_at, crossed_9x_at, crossed_10x_at,
	last_seen_at, mid_price, distance_percent, size_class, avg_level_usdt`

func (r *DensityRepo) GetConfirmedFiltered(ctx context.Context, mode string, filters []DensityFilter, maxDistancePercent float64) ([]DensityRow, error) {
	conditions := []string{"state = 'confirmed'"}
	switch mode {
	case DensityModeLegacy:
		conditions = append(conditions, "base_size > 0", "volume_usdt >= base_size")
	case DensityModeV2:
		conditions = append(conditions, "size_class <> ''")
	default:
		return nil, fmt.Errorf("unknown density mode %q", mode)
	}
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

	query := fmt.Sprintf(`
		SELECT %s
		FROM densities
		WHERE %s
	`, densitySelectColumns, strings.Join(conditions, " AND "))

	return r.queryRows(ctx, query, args...)
}

func (r *DensityRepo) queryRows(ctx context.Context, query string, args ...any) ([]DensityRow, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []DensityRow
	for rows.Next() {
		var d DensityRow
		if err := rows.Scan(
			&d.ID, &d.Exchange, &d.MarketType, &d.Symbol, &d.Side, &d.Price, &d.VolumeUSDT, &d.State, &d.BaseAsset, &d.BaseSize,
			&d.Crossed1xAt, &d.Crossed2xAt, &d.Crossed3xAt, &d.Crossed4xAt, &d.Crossed5xAt,
			&d.Crossed6xAt, &d.Crossed7xAt, &d.Crossed8xAt, &d.Crossed9xAt, &d.Crossed10xAt,
			&d.LastSeenAt, &d.MidPrice, &d.DistancePercent, &d.SizeClass, &d.AvgLevelUSDT,
		); err != nil {
			return nil, err
		}
		result = append(result, d)
	}
	return result, rows.Err()
}

func (r *DensityRepo) GetByExchangeMarket(ctx context.Context, exchange, marketType string) ([]DensityRow, error) {
	return r.queryRows(ctx, fmt.Sprintf(`
		SELECT %s
		FROM densities
		WHERE state = 'confirmed' AND exchange = $1 AND market_type = $2
	`, densitySelectColumns), exchange, marketType)
}

func (r *DensityRepo) DeleteIgnoredBaseAssets(ctx context.Context, exchange, marketType string, ignored []string) (int64, error) {
	if len(ignored) == 0 {
		return 0, nil
	}
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM densities
		WHERE exchange = $1 AND market_type = $2 AND base_asset = ANY($3::text[])
	`, exchange, marketType, ignored)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
