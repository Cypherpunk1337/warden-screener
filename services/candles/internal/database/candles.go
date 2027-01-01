package database

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Candle struct {
	Symbol             string
	OpenTime           int64
	CloseTime          int64
	Open               float64
	High               float64
	Low                float64
	Close              float64
	VolumeUSDT         float64
	TradeCount         *int64
	TakerBuyVolumeUSDT *float64
}

type CandlesRepo struct {
	pool      *pgxpool.Pool
	tableName string
}

func NewCandlesRepo(pool *pgxpool.Pool, exchange, marketType, interval string) *CandlesRepo {
	return &CandlesRepo{
		pool:      pool,
		tableName: fmt.Sprintf("candles_%s_%s_%s", exchange, marketType, interval),
	}
}

func (r *CandlesRepo) Upsert(ctx context.Context, candles []Candle) error {
	if len(candles) == 0 {
		return nil
	}

	merged := make([]Candle, 0, len(candles))
	positions := make(map[struct {
		symbol string
		time   int64
	}]int, len(candles))
	for _, c := range candles {
		key := struct {
			symbol string
			time   int64
		}{c.Symbol, c.OpenTime}
		if i, ok := positions[key]; ok {
			if c.TradeCount == nil {
				c.TradeCount = merged[i].TradeCount
			}
			if c.TakerBuyVolumeUSDT == nil {
				c.TakerBuyVolumeUSDT = merged[i].TakerBuyVolumeUSDT
			}
			merged[i] = c
		} else {
			positions[key] = len(merged)
			merged = append(merged, c)
		}
	}
	sort.Slice(merged, func(i, j int) bool {
		if merged[i].Symbol != merged[j].Symbol {
			return merged[i].Symbol < merged[j].Symbol
		}
		return merged[i].OpenTime < merged[j].OpenTime
	})
	symbols := make([]string, len(merged))
	openTimes, closeTimes := make([]int64, len(merged)), make([]int64, len(merged))
	opens, highs := make([]float64, len(merged)), make([]float64, len(merged))
	lows, closes := make([]float64, len(merged)), make([]float64, len(merged))
	volumes := make([]float64, len(merged))
	trades, buys := make([]*int64, len(merged)), make([]*float64, len(merged))
	for i, c := range merged {
		symbols[i], openTimes[i], closeTimes[i] = c.Symbol, c.OpenTime, c.CloseTime
		opens[i], highs[i], lows[i], closes[i] = c.Open, c.High, c.Low, c.Close
		volumes[i], trades[i], buys[i] = c.VolumeUSDT, c.TradeCount, c.TakerBuyVolumeUSDT
	}
	query := fmt.Sprintf(`
  INSERT INTO %s AS stored (symbol, open_time, close_time, open, high, low, close, volume_usdt, trade_count, taker_buy_volume_usdt)
  SELECT * FROM unnest($1::text[], $2::bigint[], $3::bigint[], $4::double precision[],
   $5::double precision[], $6::double precision[], $7::double precision[], $8::double precision[],
   $9::bigint[], $10::double precision[])
  ON CONFLICT (symbol, open_time) DO UPDATE SET
   close_time = EXCLUDED.close_time, open = EXCLUDED.open, high = EXCLUDED.high,
   low = EXCLUDED.low, close = EXCLUDED.close, volume_usdt = EXCLUDED.volume_usdt,
   trade_count = COALESCE(EXCLUDED.trade_count, stored.trade_count),
   taker_buy_volume_usdt = COALESCE(EXCLUDED.taker_buy_volume_usdt, stored.taker_buy_volume_usdt)
  WHERE (stored.close_time, stored.open, stored.high, stored.low, stored.close, stored.volume_usdt,
   stored.trade_count, stored.taker_buy_volume_usdt) IS DISTINCT FROM
   (EXCLUDED.close_time, EXCLUDED.open, EXCLUDED.high, EXCLUDED.low, EXCLUDED.close, EXCLUDED.volume_usdt,
   COALESCE(EXCLUDED.trade_count, stored.trade_count), COALESCE(EXCLUDED.taker_buy_volume_usdt, stored.taker_buy_volume_usdt))
 `, r.tableName)
	_, err := r.pool.Exec(ctx, query, symbols, openTimes, closeTimes, opens, highs, lows, closes, volumes, trades, buys)
	if err != nil {
		return fmt.Errorf("upsert candles: %w", err)
	}
	return nil
}

func (r *CandlesRepo) TrimBefore(ctx context.Context, symbol string, cutoff int64) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE symbol = $1 AND open_time < $2`, r.tableName)
	_, err := r.pool.Exec(ctx, query, symbol, cutoff)
	return err
}

func (r *CandlesRepo) TrimBeforeBatch(ctx context.Context, symbols []string, cutoffs []int64) error {
	if len(symbols) != len(cutoffs) {
		return fmt.Errorf("symbols and cutoffs length mismatch: %d vs %d", len(symbols), len(cutoffs))
	}
	if len(symbols) == 0 {
		return nil
	}
	query := fmt.Sprintf(`DELETE FROM %s WHERE symbol = $1 AND open_time < $2`, r.tableName)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin trim tx: %w", err)
	}
	defer tx.Rollback(ctx)
	batch := &pgx.Batch{}
	for i, symbol := range symbols {
		batch.Queue(query, symbol, cutoffs[i])
	}
	results := tx.SendBatch(ctx, batch)
	for range symbols {
		if _, err := results.Exec(); err != nil {
			results.Close()
			return err
		}
	}
	if err := results.Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type GapRange struct {
	After  int64
	Before int64
}

type SymbolState struct {
	Count         int
	FirstOpenTime int64
	LastOpenTime  int64
	Gaps          []GapRange
}

func (r *CandlesRepo) SymbolStates(ctx context.Context, symbols []string, windowSize int, intervalMs int64) (map[string]SymbolState, error) {
	result := make(map[string]SymbolState, len(symbols))
	if len(symbols) == 0 {
		return result, nil
	}
	query := fmt.Sprintf(`SELECT symbol, count(*), min(open_time), max(open_time) FROM %s WHERE symbol = ANY($1) GROUP BY symbol`, r.tableName)
	rows, err := r.pool.Query(ctx, query, symbols)
	if err != nil {
		return nil, err
	}
	var gapped []string
	for rows.Next() {
		var symbol string
		var state SymbolState
		if err := rows.Scan(&symbol, &state.Count, &state.FirstOpenTime, &state.LastOpenTime); err != nil {
			rows.Close()
			return nil, err
		}
		if int64(state.Count) != (state.LastOpenTime-state.FirstOpenTime)/intervalMs+1 {
			gapped = append(gapped, symbol)
		}
		result[symbol] = state
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(gapped) == 0 {
		return result, nil
	}

	gapQuery := fmt.Sprintf(`
		SELECT symbol, prev_time, open_time
		FROM (
			SELECT symbol, open_time,
				lag(open_time) OVER w AS prev_time,
				count(*) OVER (PARTITION BY symbol) - row_number() OVER w AS rows_after
			FROM %s
			WHERE symbol = ANY($1)
			WINDOW w AS (PARTITION BY symbol ORDER BY open_time)
		) ordered
		WHERE open_time - prev_time > $2 AND rows_after <= $3 - 2
		ORDER BY symbol, open_time
	`, r.tableName)
	gapRows, err := r.pool.Query(ctx, gapQuery, gapped, intervalMs, windowSize)
	if err != nil {
		return nil, err
	}
	defer gapRows.Close()
	for gapRows.Next() {
		var symbol string
		var gap GapRange
		if err := gapRows.Scan(&symbol, &gap.After, &gap.Before); err != nil {
			return nil, err
		}
		state := result[symbol]
		state.Gaps = append(state.Gaps, gap)
		result[symbol] = state
	}
	return result, gapRows.Err()
}

type TailState struct {
	Count        int
	LastOpenTime int64
}

func (r *CandlesRepo) TailStates(ctx context.Context, symbols []string, afters []int64) (map[string]TailState, error) {
	if len(symbols) != len(afters) {
		return nil, fmt.Errorf("symbols and afters length mismatch: %d vs %d", len(symbols), len(afters))
	}
	result := make(map[string]TailState, len(symbols))
	if len(symbols) == 0 {
		return result, nil
	}
	query := fmt.Sprintf(`
		SELECT t.symbol, count(c.open_time), coalesce(max(c.open_time), 0)
		FROM unnest($1::text[], $2::bigint[]) AS t(symbol, after)
		LEFT JOIN LATERAL (SELECT open_time FROM %s WHERE symbol = t.symbol AND open_time > t.after OFFSET 0) c ON true
		GROUP BY t.symbol
	`, r.tableName)
	rows, err := r.pool.Query(ctx, query, symbols, afters)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var symbol string
		var state TailState
		if err := rows.Scan(&symbol, &state.Count, &state.LastOpenTime); err != nil {
			return nil, err
		}
		result[symbol] = state
	}
	return result, rows.Err()
}

func (r *CandlesRepo) GetLastOpenTime(ctx context.Context, symbol string) (int64, bool, error) {
	query := fmt.Sprintf(`
		SELECT open_time FROM %s
		WHERE symbol = $1
		ORDER BY open_time DESC
		LIMIT 1
	`, r.tableName)

	var openTime int64
	err := r.pool.QueryRow(ctx, query, symbol).Scan(&openTime)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, err
	}
	return openTime, true, nil
}

func (r *CandlesRepo) GetLastOpenTimes(ctx context.Context, symbols []string) (map[string]int64, error) {
	query := fmt.Sprintf(`SELECT requested.symbol, latest.open_time FROM unnest($1::text[]) requested(symbol)
 LEFT JOIN LATERAL (SELECT open_time FROM %s WHERE symbol=requested.symbol ORDER BY open_time DESC LIMIT 1) latest ON true`, r.tableName)
	rows, err := r.pool.Query(ctx, query, symbols)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]int64, len(symbols))
	for rows.Next() {
		var symbol string
		var last *int64
		if err := rows.Scan(&symbol, &last); err != nil {
			return nil, err
		}
		if last != nil {
			result[symbol] = *last
		}
	}
	return result, rows.Err()
}

func (r *CandlesRepo) CountBySymbol(ctx context.Context, symbol string) (int, error) {
	query := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE symbol = $1`, r.tableName)
	var count int
	err := r.pool.QueryRow(ctx, query, symbol).Scan(&count)
	return count, err
}

func (r *CandlesRepo) GetFirstOpenTime(ctx context.Context, symbol string) (int64, bool, error) {
	query := fmt.Sprintf(`
		SELECT open_time FROM %s
		WHERE symbol = $1
		ORDER BY open_time ASC
		LIMIT 1
	`, r.tableName)

	var openTime int64
	err := r.pool.QueryRow(ctx, query, symbol).Scan(&openTime)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, err
	}
	return openTime, true, nil
}

func (r *CandlesRepo) GetOpenTimes(ctx context.Context, symbol string, limit int) ([]int64, error) {
	query := fmt.Sprintf(`SELECT open_time FROM (SELECT open_time FROM %s WHERE symbol = $1
 ORDER BY open_time DESC LIMIT $2) recent ORDER BY open_time`, r.tableName)
	rows, err := r.pool.Query(ctx, query, symbol, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []int64
	for rows.Next() {
		var openTime int64
		if err := rows.Scan(&openTime); err != nil {
			return nil, err
		}
		result = append(result, openTime)
	}
	return result, rows.Err()
}

func (r *CandlesRepo) GetAllBySymbol(ctx context.Context, symbol string) ([]Candle, error) {
	query := fmt.Sprintf(`
		SELECT symbol, open_time, close_time, open, high, low, close, volume_usdt, trade_count, taker_buy_volume_usdt
		FROM %s
		WHERE symbol = $1
		ORDER BY open_time ASC
	`, r.tableName)

	rows, err := r.pool.Query(ctx, query, symbol)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Candle
	for rows.Next() {
		var c Candle
		if err := rows.Scan(&c.Symbol, &c.OpenTime, &c.CloseTime, &c.Open, &c.High, &c.Low, &c.Close, &c.VolumeUSDT, &c.TradeCount, &c.TakerBuyVolumeUSDT); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

func (r *CandlesRepo) GetRange(ctx context.Context, symbol string, from, to int64) ([]Candle, error) {
	query := fmt.Sprintf(`
		SELECT symbol, open_time, close_time, open, high, low, close, volume_usdt, trade_count, taker_buy_volume_usdt
		FROM %s
		WHERE symbol = $1 AND open_time >= $2 AND open_time < $3
		ORDER BY open_time ASC
	`, r.tableName)

	rows, err := r.pool.Query(ctx, query, symbol, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Candle
	for rows.Next() {
		var c Candle
		if err := rows.Scan(&c.Symbol, &c.OpenTime, &c.CloseTime, &c.Open, &c.High, &c.Low, &c.Close, &c.VolumeUSDT, &c.TradeCount, &c.TakerBuyVolumeUSDT); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

func (r *CandlesRepo) GetRangeBySymbols(ctx context.Context, symbols []string, from, to int64) (map[string][]Candle, error) {
	result := make(map[string][]Candle, len(symbols))
	if len(symbols) == 0 {
		return result, nil
	}
	query := fmt.Sprintf(`
		SELECT symbol, open_time, close_time, open, high, low, close, volume_usdt, trade_count, taker_buy_volume_usdt
		FROM %s
		WHERE symbol = ANY($1) AND open_time >= $2 AND open_time < $3
		ORDER BY symbol, open_time
	`, r.tableName)
	rows, err := r.pool.Query(ctx, query, symbols, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c Candle
		if err := rows.Scan(&c.Symbol, &c.OpenTime, &c.CloseTime, &c.Open, &c.High, &c.Low, &c.Close, &c.VolumeUSDT, &c.TradeCount, &c.TakerBuyVolumeUSDT); err != nil {
			return nil, err
		}
		result[c.Symbol] = append(result[c.Symbol], c)
	}
	return result, rows.Err()
}

func (r *CandlesRepo) GetLastPricesBySymbols(ctx context.Context, symbols []string, limit int) (map[string][]Candle, error) {
	result := make(map[string][]Candle, len(symbols))
	if len(symbols) == 0 {
		return result, nil
	}
	query := fmt.Sprintf(`
		SELECT c.symbol, c.open_time, c.high, c.low, c.close
		FROM unnest($1::text[]) AS requested(symbol)
		CROSS JOIN LATERAL (
			SELECT symbol, open_time, high, low, close
			FROM %s
			WHERE symbol = requested.symbol
			ORDER BY open_time DESC
			LIMIT $2
		) c
	`, r.tableName)

	rows, err := r.pool.Query(ctx, query, symbols, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var c Candle
		if err := rows.Scan(&c.Symbol, &c.OpenTime, &c.High, &c.Low, &c.Close); err != nil {
			return nil, err
		}
		result[c.Symbol] = append(result[c.Symbol], c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, candles := range result {
		slices.SortFunc(candles, func(a, b Candle) int { return cmp.Compare(a.OpenTime, b.OpenTime) })
	}
	return result, nil
}

func (r *CandlesRepo) GetLastNBySymbols(ctx context.Context, symbols []string, limit int) (map[string][]Candle, error) {
	result := make(map[string][]Candle, len(symbols))
	if len(symbols) == 0 {
		return result, nil
	}
	query := fmt.Sprintf(`
		SELECT c.symbol, c.open_time, c.close_time, c.open, c.high, c.low, c.close, c.volume_usdt, c.trade_count, c.taker_buy_volume_usdt
		FROM unnest($1::text[]) AS requested(symbol)
		CROSS JOIN LATERAL (
			SELECT symbol, open_time, close_time, open, high, low, close, volume_usdt, trade_count, taker_buy_volume_usdt
			FROM %s
			WHERE symbol = requested.symbol
			ORDER BY open_time DESC
			LIMIT $2
		) c
	`, r.tableName)
	rows, err := r.pool.Query(ctx, query, symbols, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c Candle
		if err := rows.Scan(&c.Symbol, &c.OpenTime, &c.CloseTime, &c.Open, &c.High, &c.Low, &c.Close, &c.VolumeUSDT, &c.TradeCount, &c.TakerBuyVolumeUSDT); err != nil {
			return nil, err
		}
		result[c.Symbol] = append(result[c.Symbol], c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, candles := range result {
		slices.SortFunc(candles, func(a, b Candle) int { return cmp.Compare(a.OpenTime, b.OpenTime) })
	}
	return result, nil
}

func (r *CandlesRepo) GetLastN(ctx context.Context, symbol string, limit int) ([]Candle, error) {
	query := fmt.Sprintf(`
		SELECT symbol, open_time, close_time, open, high, low, close, volume_usdt, trade_count, taker_buy_volume_usdt
		FROM %s
		WHERE symbol = $1
		ORDER BY open_time DESC
		LIMIT $2
	`, r.tableName)

	rows, err := r.pool.Query(ctx, query, symbol, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Candle
	for rows.Next() {
		var c Candle
		if err := rows.Scan(&c.Symbol, &c.OpenTime, &c.CloseTime, &c.Open, &c.High, &c.Low, &c.Close, &c.VolumeUSDT, &c.TradeCount, &c.TakerBuyVolumeUSDT); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result, nil
}

func (r *CandlesRepo) DeleteBySymbol(ctx context.Context, symbol string) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE symbol = $1`, r.tableName)
	_, err := r.pool.Exec(ctx, query, symbol)
	return err
}

func (r *CandlesRepo) DistinctSymbols(ctx context.Context) ([]string, error) {
	query := fmt.Sprintf(`WITH RECURSIVE s AS (
		SELECT min(symbol) AS symbol FROM %[1]s
		UNION ALL
		SELECT (SELECT min(symbol) FROM %[1]s WHERE symbol > s.symbol) FROM s WHERE s.symbol IS NOT NULL
	) SELECT symbol FROM s WHERE symbol IS NOT NULL`, r.tableName)
	rows, err := r.pool.Query(ctx, query)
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
