package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Series struct {
	SeriesID      string
	Pattern       string
	BaseAsset     string
	Symbol        string
	Exchange      string
	MarketType    string
	Side          string
	IntervalSec   float64
	AvgNotional   float64
	TotalNotional float64
	PrintsCount   int
	FirstPrice    float64
	LastPrice     float64
	MovePct       float64
	StartedAt     time.Time
	DetectedAt    *time.Time
	LastPrintAt   time.Time
	FinishedAt    *time.Time
	Prints        []byte
}

type SeriesFilter struct {
	Exchanges   []string
	MarketTypes []string
	BaseAssets  []string
	Since       time.Time
	ActiveOnly  bool
	Limit       int
}

type SeriesRepo struct {
	pool *pgxpool.Pool
}

func NewSeriesRepo(pool *pgxpool.Pool) *SeriesRepo {
	return &SeriesRepo{pool: pool}
}

func (r *SeriesRepo) UpsertBatch(ctx context.Context, rows []Series) error {
	if len(rows) == 0 {
		return nil
	}

	n := len(rows)
	seriesIDs, patterns, baseAssets, symbols := make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	exchanges, marketTypes, sides := make([]string, n), make([]string, n), make([]string, n)
	intervals, avgNotionals, totalNotionals := make([]float64, n), make([]float64, n), make([]float64, n)
	printsCounts := make([]int32, n)
	firstPrices, lastPrices, moves := make([]float64, n), make([]float64, n), make([]float64, n)
	startedAt, lastPrintAt := make([]time.Time, n), make([]time.Time, n)
	detectedAt, finishedAt := make([]*time.Time, n), make([]*time.Time, n)
	prints := make([][]byte, n)

	for i, row := range rows {
		seriesIDs[i], patterns[i], baseAssets[i], symbols[i] = row.SeriesID, row.Pattern, row.BaseAsset, row.Symbol
		exchanges[i], marketTypes[i], sides[i] = row.Exchange, row.MarketType, row.Side
		intervals[i], avgNotionals[i], totalNotionals[i] = row.IntervalSec, row.AvgNotional, row.TotalNotional
		printsCounts[i] = int32(row.PrintsCount)
		firstPrices[i], lastPrices[i], moves[i] = row.FirstPrice, row.LastPrice, row.MovePct
		startedAt[i], lastPrintAt[i], finishedAt[i] = row.StartedAt, row.LastPrintAt, row.FinishedAt
		detectedAt[i] = row.DetectedAt
		prints[i] = row.Prints
	}

	if _, err := r.pool.Exec(ctx, `
		INSERT INTO algo_series (
			series_id, pattern, base_asset, symbol, exchange, market_type, side,
			interval_sec, avg_notional, total_notional, prints_count,
			first_price, last_price, move_pct,
			started_at, last_print_at, finished_at, prints, detected_at
		)
		SELECT t.series_id, t.pattern, t.base_asset, t.symbol, t.exchange, t.market_type, t.side,
			t.interval_sec, t.avg_notional, t.total_notional, t.prints_count,
			t.first_price, t.last_price, t.move_pct,
			t.started_at, t.last_print_at, t.finished_at, t.prints, t.detected_at
		FROM unnest(
			$1::text[], $2::text[], $3::text[], $4::text[], $5::text[], $6::text[], $7::text[],
			$8::numeric[], $9::numeric[], $10::numeric[], $11::integer[],
			$12::numeric[], $13::numeric[], $14::numeric[],
			$15::timestamptz[], $16::timestamptz[], $17::timestamptz[], $18::jsonb[], $19::timestamptz[]
		) AS t(series_id, pattern, base_asset, symbol, exchange, market_type, side,
			interval_sec, avg_notional, total_notional, prints_count,
			first_price, last_price, move_pct,
			started_at, last_print_at, finished_at, prints, detected_at)
		ON CONFLICT (series_id) DO UPDATE SET
			interval_sec = EXCLUDED.interval_sec,
			avg_notional = EXCLUDED.avg_notional,
			total_notional = EXCLUDED.total_notional,
			prints_count = EXCLUDED.prints_count,
			last_price = EXCLUDED.last_price,
			move_pct = EXCLUDED.move_pct,
			last_print_at = EXCLUDED.last_print_at,
			finished_at = EXCLUDED.finished_at,
			prints = COALESCE(EXCLUDED.prints, algo_series.prints),
			detected_at = COALESCE(algo_series.detected_at, EXCLUDED.detected_at)
	`,
		seriesIDs, patterns, baseAssets, symbols, exchanges, marketTypes, sides,
		intervals, avgNotionals, totalNotionals, printsCounts,
		firstPrices, lastPrices, moves,
		startedAt, lastPrintAt, finishedAt, prints, detectedAt,
	); err != nil {
		return fmt.Errorf("upsert algo series batch: %w", err)
	}
	return nil
}

func (r *SeriesRepo) DeleteOlderThan(ctx context.Context, exchange, marketType string, cutoff time.Time) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM algo_series
		WHERE exchange = $1 AND market_type = $2 AND started_at < $3
	`, exchange, marketType, cutoff)
	if err != nil {
		return 0, fmt.Errorf("delete old algo series: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *SeriesRepo) List(ctx context.Context, filter SeriesFilter) ([]Series, error) {
	query := `
		SELECT series_id, pattern, base_asset, symbol, exchange, market_type, side,
			interval_sec, avg_notional, total_notional, prints_count,
			first_price, last_price, move_pct,
			started_at, last_print_at, finished_at, prints, detected_at
		FROM algo_series
		WHERE started_at >= $1
	`
	args := []any{filter.Since}

	if len(filter.Exchanges) > 0 {
		args = append(args, filter.Exchanges)
		query += fmt.Sprintf(" AND exchange = ANY($%d)", len(args))
	}
	if len(filter.MarketTypes) > 0 {
		args = append(args, filter.MarketTypes)
		query += fmt.Sprintf(" AND market_type = ANY($%d)", len(args))
	}
	if len(filter.BaseAssets) > 0 {
		args = append(args, filter.BaseAssets)
		query += fmt.Sprintf(" AND base_asset = ANY($%d)", len(args))
	}
	if filter.ActiveOnly {
		query += " AND finished_at IS NULL"
	}

	args = append(args, filter.Limit)
	query += fmt.Sprintf(" ORDER BY started_at DESC LIMIT $%d", len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list algo series: %w", err)
	}
	defer rows.Close()

	result := make([]Series, 0, filter.Limit)
	for rows.Next() {
		var s Series
		if err := rows.Scan(
			&s.SeriesID, &s.Pattern, &s.BaseAsset, &s.Symbol, &s.Exchange, &s.MarketType, &s.Side,
			&s.IntervalSec, &s.AvgNotional, &s.TotalNotional, &s.PrintsCount,
			&s.FirstPrice, &s.LastPrice, &s.MovePct,
			&s.StartedAt, &s.LastPrintAt, &s.FinishedAt, &s.Prints, &s.DetectedAt,
		); err != nil {
			return nil, fmt.Errorf("scan algo series: %w", err)
		}
		result = append(result, s)
	}
	return result, rows.Err()
}
