package database

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Metrics struct {
	Exchange        string
	MarketType      string
	Symbol          string
	Volume24hUSDT   *float64
	Change24hPct    *float64
	TradeCount24h   *int64
	NATR            *float64
	NATR1m30        *float64
	NATR5m14        *float64
	Correlation     *float64
	Range5m         *float64
	TickerUpdatedAt *time.Time
	CandleUpdatedAt *time.Time
}

type MetricsRepo struct {
	pool *pgxpool.Pool
}

func NewMetricsRepo(pool *pgxpool.Pool) *MetricsRepo {
	return &MetricsRepo{pool: pool}
}

type TickerMetric struct {
	Symbol        string
	Volume24hUSDT float64
	Change24hPct  float64
	TradeCount24h *int64
}

func (r *MetricsRepo) UpsertTickerMetricsBatch(ctx context.Context, exchange, marketType string, rows []TickerMetric) error {
	if len(rows) == 0 {
		return nil
	}
	slices.SortFunc(rows, func(a, b TickerMetric) int { return strings.Compare(a.Symbol, b.Symbol) })

	symbols := make([]string, len(rows))
	volumes := make([]float64, len(rows))
	changes := make([]float64, len(rows))
	counts := make([]*int64, len(rows))
	for i, row := range rows {
		symbols[i] = row.Symbol
		volumes[i] = row.Volume24hUSDT
		changes[i] = row.Change24hPct
		counts[i] = row.TradeCount24h
	}

	_, err := r.pool.Exec(ctx, `
		INSERT INTO metrics (exchange, market_type, symbol, volume24h_usdt, change24h_pct, trade_count_24h, ticker_updated_at)
		SELECT $1, $2, t.symbol, t.vol, t.chg, t.cnt, $7
		FROM unnest($3::text[], $4::double precision[], $5::double precision[], $6::bigint[]) AS t(symbol, vol, chg, cnt)
		ON CONFLICT (exchange, market_type, symbol)
		DO UPDATE SET
			volume24h_usdt = EXCLUDED.volume24h_usdt,
			change24h_pct = EXCLUDED.change24h_pct,
			trade_count_24h = COALESCE(EXCLUDED.trade_count_24h, metrics.trade_count_24h),
			ticker_updated_at = EXCLUDED.ticker_updated_at
		WHERE (metrics.volume24h_usdt, metrics.change24h_pct, metrics.trade_count_24h) IS DISTINCT FROM
			(EXCLUDED.volume24h_usdt, EXCLUDED.change24h_pct, COALESCE(EXCLUDED.trade_count_24h, metrics.trade_count_24h))
	`, exchange, marketType, symbols, volumes, changes, counts, time.Now())
	return err
}

func (r *MetricsRepo) GetAll(ctx context.Context, exchange, marketType string) ([]Metrics, error) {
	return r.get(ctx, exchange, marketType, nil)
}

func (r *MetricsRepo) GetBySymbols(ctx context.Context, exchange, marketType string, symbols []string) ([]Metrics, error) {
	if len(symbols) == 0 {
		return nil, nil
	}
	return r.get(ctx, exchange, marketType, symbols)
}

func (r *MetricsRepo) get(ctx context.Context, exchange, marketType string, symbols []string) ([]Metrics, error) {
	query := `
		SELECT exchange, market_type, symbol, volume24h_usdt, change24h_pct, trade_count_24h, natr, natr_1m_30, natr_5m_14, correlation, range_5m, ticker_updated_at, candle_updated_at
		FROM metrics
		WHERE exchange = $1 AND market_type = $2
		ORDER BY symbol
	`
	args := []any{exchange, marketType}
	if len(symbols) > 0 {
		query = `
		SELECT exchange, market_type, symbol, volume24h_usdt, change24h_pct, trade_count_24h, natr, natr_1m_30, natr_5m_14, correlation, range_5m, ticker_updated_at, candle_updated_at
		FROM metrics
		WHERE exchange = $1 AND market_type = $2 AND symbol = ANY($3::text[])
		ORDER BY symbol
	`
		args = append(args, symbols)
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Metrics
	for rows.Next() {
		var m Metrics
		if err := rows.Scan(&m.Exchange, &m.MarketType, &m.Symbol, &m.Volume24hUSDT, &m.Change24hPct, &m.TradeCount24h, &m.NATR, &m.NATR1m30, &m.NATR5m14, &m.Correlation, &m.Range5m, &m.TickerUpdatedAt, &m.CandleUpdatedAt); err != nil {
			return nil, err
		}
		result = append(result, m)
	}
	return result, rows.Err()
}

type CandleMetric struct {
	Symbol      string
	NATR        *float64
	NATR1m30    *float64
	NATR5m14    *float64
	Correlation *float64
	Range5m     *float64
	UpdatedAt   time.Time
}

func (r *MetricsRepo) UpsertCandleMetricsBatch(ctx context.Context, exchange, marketType string, rows []CandleMetric) error {
	if len(rows) == 0 {
		return nil
	}
	slices.SortFunc(rows, func(a, b CandleMetric) int { return strings.Compare(a.Symbol, b.Symbol) })

	symbols := make([]string, len(rows))
	natr, natr1m30, natr5m14 := make([]*float64, len(rows)), make([]*float64, len(rows)), make([]*float64, len(rows))
	correlation, range5m := make([]*float64, len(rows)), make([]*float64, len(rows))
	updatedAt := make([]time.Time, len(rows))
	for i, row := range rows {
		symbols[i] = row.Symbol
		natr[i], natr1m30[i], natr5m14[i] = row.NATR, row.NATR1m30, row.NATR5m14
		correlation[i], range5m[i], updatedAt[i] = row.Correlation, row.Range5m, row.UpdatedAt
	}

	_, err := r.pool.Exec(ctx, `
		INSERT INTO metrics (exchange, market_type, symbol, natr, natr_1m_30, natr_5m_14, correlation, range_5m, candle_updated_at)
		SELECT $1, $2, t.symbol, t.natr, t.natr_1m_30, t.natr_5m_14, t.correlation, t.range_5m, t.updated_at
		FROM unnest($3::text[], $4::double precision[], $5::double precision[], $6::double precision[],
			$7::double precision[], $8::double precision[], $9::timestamptz[])
			AS t(symbol, natr, natr_1m_30, natr_5m_14, correlation, range_5m, updated_at)
		ON CONFLICT (exchange, market_type, symbol)
		DO UPDATE SET
			natr = COALESCE(EXCLUDED.natr, metrics.natr),
			natr_1m_30 = COALESCE(EXCLUDED.natr_1m_30, metrics.natr_1m_30),
			natr_5m_14 = COALESCE(EXCLUDED.natr_5m_14, metrics.natr_5m_14),
			correlation = COALESCE(EXCLUDED.correlation, metrics.correlation),
			range_5m = COALESCE(EXCLUDED.range_5m, metrics.range_5m),
			candle_updated_at = EXCLUDED.candle_updated_at
	`, exchange, marketType, symbols, natr, natr1m30, natr5m14, correlation, range5m, updatedAt)
	return err
}
