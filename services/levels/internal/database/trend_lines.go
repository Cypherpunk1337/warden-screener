package database

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type TrendLine struct {
	ID          int64
	Exchange    string
	MarketType  string
	Symbol      string
	Timeframe   string
	Side        string
	Slope       float64
	StartTime   time.Time
	StartPrice  float64
	EndTime     time.Time
	EndPrice    float64
	TouchCount  int
	Touches     []time.Time
	TouchPrices []float64
}

const trendLineColumns = `id, exchange, market_type, symbol, timeframe, side, slope,
		       start_time, start_price, end_time, end_price, touch_count, touches, touch_prices`

func (r *LevelsRepo) LoadTrendLines(ctx context.Context, exchange, marketType, symbol, timeframe string) ([]TrendLine, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+trendLineColumns+`
		FROM trend_lines
		WHERE exchange = $1 AND market_type = $2 AND symbol = $3 AND timeframe = $4
		ORDER BY touch_count DESC
	`, exchange, marketType, symbol, timeframe)
	if err != nil {
		return nil, err
	}
	return scanTrendLines(rows)
}

func (r *LevelsRepo) LoadTrendLinesBySymbols(ctx context.Context, exchange, marketType string, symbols []string) (map[string][]TrendLine, error) {
	result := make(map[string][]TrendLine, len(symbols))
	if len(symbols) == 0 {
		return result, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT `+trendLineColumns+`
		FROM trend_lines
		WHERE exchange = $1 AND market_type = $2 AND symbol = ANY($3::text[])
		ORDER BY symbol, timeframe, touch_count DESC
	`, exchange, marketType, symbols)
	if err != nil {
		return nil, err
	}
	lines, err := scanTrendLines(rows)
	if err != nil {
		return nil, err
	}
	for _, l := range lines {
		result[l.Symbol] = append(result[l.Symbol], l)
	}
	return result, nil
}

func scanTrendLines(rows pgx.Rows) ([]TrendLine, error) {
	defer rows.Close()
	var lines []TrendLine
	for rows.Next() {
		var l TrendLine
		if err := rows.Scan(
			&l.ID, &l.Exchange, &l.MarketType, &l.Symbol, &l.Timeframe, &l.Side, &l.Slope,
			&l.StartTime, &l.StartPrice, &l.EndTime, &l.EndPrice, &l.TouchCount, &l.Touches, &l.TouchPrices,
		); err != nil {
			return nil, err
		}
		lines = append(lines, l)
	}
	return lines, rows.Err()
}

func trendLinesEqual(a, b TrendLine) bool {
	if a.Side != b.Side || a.Slope != b.Slope || a.TouchCount != b.TouchCount ||
		a.StartPrice != b.StartPrice || a.EndPrice != b.EndPrice ||
		!a.StartTime.Equal(b.StartTime) || !a.EndTime.Equal(b.EndTime) ||
		len(a.Touches) != len(b.Touches) || len(a.TouchPrices) != len(b.TouchPrices) {
		return false
	}
	for i := range a.Touches {
		if !a.Touches[i].Equal(b.Touches[i]) {
			return false
		}
	}
	for i := range a.TouchPrices {
		if a.TouchPrices[i] != b.TouchPrices[i] {
			return false
		}
	}
	return true
}

func matchStoredTrendLines(stored, lines []TrendLine) ([]int64, bool) {
	if len(stored) != len(lines) {
		return nil, false
	}
	ids := make([]int64, len(lines))
	used := make([]bool, len(stored))
	for i, l := range lines {
		found := -1
		for j, s := range stored {
			if used[j] || !trendLinesEqual(s, l) {
				continue
			}
			found = j
			break
		}
		if found == -1 {
			return nil, false
		}
		used[found] = true
		ids[i] = stored[found].ID
	}
	return ids, true
}

func (r *LevelsRepo) ReplaceTrendLines(ctx context.Context, exchange, marketType, symbol, timeframe string, stored, lines []TrendLine) ([]int64, error) {
	if ids, ok := matchStoredTrendLines(stored, lines); ok {
		return ids, nil
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	batch := &pgx.Batch{}
	batch.Queue(`
		DELETE FROM trend_lines
		WHERE exchange = $1 AND market_type = $2 AND symbol = $3 AND timeframe = $4
	`, exchange, marketType, symbol, timeframe)
	for _, l := range lines {
		batch.Queue(`
			INSERT INTO trend_lines (exchange, market_type, symbol, timeframe, side, slope, start_time, start_price, end_time, end_price, touch_count, touches, touch_prices)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			RETURNING id
		`, exchange, marketType, symbol, timeframe, l.Side, l.Slope, l.StartTime, l.StartPrice, l.EndTime, l.EndPrice, l.TouchCount, l.Touches, l.TouchPrices)
	}

	results := tx.SendBatch(ctx, batch)
	if _, err := results.Exec(); err != nil {
		results.Close()
		return nil, err
	}
	ids := make([]int64, len(lines))
	for i := range lines {
		if err := results.QueryRow().Scan(&ids[i]); err != nil {
			results.Close()
			return nil, err
		}
	}
	if err := results.Close(); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return ids, nil
}
