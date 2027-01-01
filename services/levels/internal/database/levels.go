package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Level struct {
	ID                int64
	Exchange          string
	MarketType        string
	Symbol            string
	Side              string
	Timeframe         string
	Price             float64
	LevelTimestamp    time.Time
	TouchCount        int
	Touches           []time.Time
	Breakout          bool
	BreakoutTimestamp *time.Time
}

type LevelsRepo struct {
	pool *pgxpool.Pool
}

func NewLevelsRepo(pool *pgxpool.Pool) *LevelsRepo {
	return &LevelsRepo{pool: pool}
}

func (r *LevelsRepo) LoadLevels(ctx context.Context, exchange, marketType, symbol, timeframe string) ([]Level, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, exchange, market_type, symbol, side, timeframe, price,
		       level_timestamp, touch_count, touches, breakout, breakout_timestamp
		FROM levels
		WHERE exchange = $1 AND market_type = $2 AND symbol = $3 AND timeframe = $4
		ORDER BY level_timestamp DESC
	`, exchange, marketType, symbol, timeframe)
	if err != nil {
		return nil, err
	}
	return scanLevels(rows)
}

func (r *LevelsRepo) LoadLevelsByTimeframes(ctx context.Context, exchange, marketType, symbol string, timeframes []string) (map[string][]Level, error) {
	result := make(map[string][]Level, len(timeframes))
	if len(timeframes) == 0 {
		return result, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, exchange, market_type, symbol, side, timeframe, price,
		       level_timestamp, touch_count, touches, breakout, breakout_timestamp
		FROM levels
		WHERE exchange = $1 AND market_type = $2 AND symbol = $3 AND timeframe = ANY($4::text[])
		ORDER BY timeframe, level_timestamp DESC
	`, exchange, marketType, symbol, timeframes)
	if err != nil {
		return nil, err
	}
	levels, err := scanLevels(rows)
	if err != nil {
		return nil, err
	}
	for _, l := range levels {
		result[l.Timeframe] = append(result[l.Timeframe], l)
	}
	return result, nil
}

func (r *LevelsRepo) LoadLevelsBySymbols(ctx context.Context, exchange, marketType string, symbols []string) (map[string][]Level, error) {
	result := make(map[string][]Level, len(symbols))
	if len(symbols) == 0 {
		return result, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, exchange, market_type, symbol, side, timeframe, price,
		       level_timestamp, touch_count, touches, breakout, breakout_timestamp
		FROM levels
		WHERE exchange = $1 AND market_type = $2 AND symbol = ANY($3::text[])
		ORDER BY symbol, timeframe, level_timestamp DESC
	`, exchange, marketType, symbols)
	if err != nil {
		return nil, err
	}
	levels, err := scanLevels(rows)
	if err != nil {
		return nil, err
	}
	for _, l := range levels {
		result[l.Symbol] = append(result[l.Symbol], l)
	}
	return result, nil
}

func scanLevels(rows pgx.Rows) ([]Level, error) {
	defer rows.Close()
	var levels []Level
	for rows.Next() {
		var l Level
		if err := rows.Scan(
			&l.ID, &l.Exchange, &l.MarketType, &l.Symbol, &l.Side, &l.Timeframe,
			&l.Price, &l.LevelTimestamp, &l.TouchCount, &l.Touches, &l.Breakout, &l.BreakoutTimestamp,
		); err != nil {
			return nil, err
		}
		levels = append(levels, l)
	}
	return levels, rows.Err()
}

type LevelSummary struct {
	Symbol          string
	Side            string
	Price           float64
	TouchCount      int
	DistancePercent float64
}

func (r *LevelsRepo) LoadLevelSummaries(ctx context.Context, exchange, marketType, timeframe string, minTouches int) ([]LevelSummary, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (l.symbol)
		       l.symbol, l.side, l.price, l.touch_count,
		       ABS(l.price - p.last_close) / p.last_close * 100.0 AS distance_percent
		FROM levels l
		JOIN symbol_prices p
		    ON p.exchange = l.exchange AND p.market_type = l.market_type AND p.symbol = l.symbol
		WHERE l.exchange = $1 AND l.market_type = $2 AND l.timeframe = $3
		    AND l.breakout = FALSE AND l.touch_count >= $4 AND p.last_close > 0
		ORDER BY l.symbol, ABS(l.price - p.last_close) / p.last_close ASC
	`, exchange, marketType, timeframe, minTouches)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var summaries []LevelSummary
	for rows.Next() {
		var s LevelSummary
		if err := rows.Scan(&s.Symbol, &s.Side, &s.Price, &s.TouchCount, &s.DistancePercent); err != nil {
			return nil, err
		}
		summaries = append(summaries, s)
	}
	return summaries, rows.Err()
}

func (r *LevelsRepo) UpsertSymbolPrice(ctx context.Context, exchange, marketType, symbol string, lastClose float64) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO symbol_prices (exchange, market_type, symbol, last_close, updated_at)
		VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (exchange, market_type, symbol)
		DO UPDATE SET last_close = EXCLUDED.last_close, updated_at = now()
	`, exchange, marketType, symbol, lastClose)
	return err
}

func (r *LevelsRepo) UpsertSymbolPrices(ctx context.Context, exchange, marketType string, symbols []string, lastCloses []float64) error {
	if len(symbols) == 0 {
		return nil
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO symbol_prices (exchange, market_type, symbol, last_close, updated_at)
		SELECT $1, $2, t.symbol, t.last_close, now()
		FROM unnest($3::text[], $4::double precision[]) AS t(symbol, last_close)
		ON CONFLICT (exchange, market_type, symbol)
		DO UPDATE SET last_close = EXCLUDED.last_close, updated_at = now()
	`, exchange, marketType, symbols, lastCloses)
	return err
}

func (r *LevelsRepo) UpdateLevel(ctx context.Context, l Level) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE levels
		SET price = $2, level_timestamp = $3, touch_count = $4, touches = $5, breakout = $6, breakout_timestamp = $7
		WHERE id = $1
	`, l.ID, l.Price, l.LevelTimestamp, l.TouchCount, l.Touches, l.Breakout, l.BreakoutTimestamp)
	return err
}

func timesEqual(a, b []time.Time) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].Equal(b[i]) {
			return false
		}
	}
	return true
}

func LevelUnchanged(a, b Level) bool {
	if a.Price != b.Price || a.TouchCount != b.TouchCount || a.Breakout != b.Breakout ||
		!a.LevelTimestamp.Equal(b.LevelTimestamp) || !timesEqual(a.Touches, b.Touches) {
		return false
	}
	if (a.BreakoutTimestamp == nil) != (b.BreakoutTimestamp == nil) {
		return false
	}
	if a.BreakoutTimestamp != nil && !a.BreakoutTimestamp.Equal(*b.BreakoutTimestamp) {
		return false
	}
	return true
}

func (r *LevelsRepo) ApplyLevelChanges(ctx context.Context, inserts, updates []Level, staleIDs []int64) ([]int64, error) {
	if len(inserts) == 0 && len(updates) == 0 && len(staleIDs) == 0 {
		return nil, nil
	}

	batch := &pgx.Batch{}
	if len(staleIDs) > 0 {
		batch.Queue(`DELETE FROM levels WHERE id = ANY($1)`, staleIDs)
	}
	for _, l := range inserts {
		batch.Queue(`
			INSERT INTO levels (exchange, market_type, symbol, side, timeframe, price, level_timestamp, touch_count, touches, breakout, breakout_timestamp)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT DO NOTHING
			RETURNING id
		`, l.Exchange, l.MarketType, l.Symbol, l.Side, l.Timeframe, l.Price, l.LevelTimestamp, l.TouchCount, l.Touches, l.Breakout, l.BreakoutTimestamp)
	}
	for _, l := range updates {
		batch.Queue(`
			UPDATE levels
			SET price = $2, level_timestamp = $3, touch_count = $4, touches = $5, breakout = $6, breakout_timestamp = $7
			WHERE id = $1
		`, l.ID, l.Price, l.LevelTimestamp, l.TouchCount, l.Touches, l.Breakout, l.BreakoutTimestamp)
	}
	results := r.pool.SendBatch(ctx, batch)
	if len(staleIDs) > 0 {
		if _, err := results.Exec(); err != nil {
			results.Close()
			return nil, err
		}
	}

	stored := make([]int64, len(inserts))
	for i := range inserts {
		err := results.QueryRow().Scan(&stored[i])
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			results.Close()
			return nil, err
		}
	}

	for range updates {
		if _, err := results.Exec(); err != nil {
			results.Close()
			return nil, err
		}
	}
	if err := results.Close(); err != nil {
		return nil, err
	}
	return stored, nil
}

func (r *LevelsRepo) DistinctSymbols(ctx context.Context, exchange, marketType string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT symbol FROM levels WHERE exchange = $1 AND market_type = $2
		UNION
		SELECT symbol FROM trend_lines WHERE exchange = $1 AND market_type = $2
		UNION
		SELECT symbol FROM symbol_prices WHERE exchange = $1 AND market_type = $2
	`, exchange, marketType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []string
	for rows.Next() {
		var symbol string
		if err := rows.Scan(&symbol); err != nil {
			return nil, err
		}
		result = append(result, symbol)
	}
	return result, rows.Err()
}

func (r *LevelsRepo) DeleteBySymbols(ctx context.Context, exchange, marketType string, symbols []string) error {
	if len(symbols) == 0 {
		return nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, table := range []string{"levels", "trend_lines", "symbol_prices"} {
		if _, err := tx.Exec(ctx, fmt.Sprintf(
			`DELETE FROM %s WHERE exchange = $1 AND market_type = $2 AND symbol = ANY($3)`, table,
		), exchange, marketType, symbols); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}
