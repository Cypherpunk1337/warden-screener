package database

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const benchIntervalMs = 60000

func realLayoutRepo(tb testing.TB, table string) *CandlesRepo {
	tb.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		tb.Skip("DATABASE_URL is required for PostgreSQL integration checks")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		tb.Fatal(err)
	}
	cfg.MaxConns, cfg.MinConns = 1, 0
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, fmt.Sprintf(`CREATE TEMP TABLE %s (LIKE public.candles_gate_spot_1m INCLUDING ALL)`, table))
		return err
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(pool.Close)
	return &CandlesRepo{pool: pool, tableName: table}
}

func fillHistory(tb testing.TB, r *CandlesRepo, symbols []string, window int, lastOpenTime int64, gappedSymbolEvery, gapEvery int, seed uint64) map[string][]int64 {
	tb.Helper()
	rng := rand.New(rand.NewPCG(seed, 1))
	layout := make(map[string][]int64, len(symbols))
	rows := make([][]any, 0, len(symbols)*window)
	for n, symbol := range symbols {
		gapped := gappedSymbolEvery > 0 && n%gappedSymbolEvery == 0
		times := make([]int64, 0, window)
		for i := window - 1; i >= 0; i-- {
			if gapped && rng.IntN(gapEvery) == 0 {
				continue
			}
			times = append(times, lastOpenTime-int64(i)*benchIntervalMs)
		}
		layout[symbol] = times
		for _, openTime := range times {
			rows = append(rows, []any{symbol, openTime, openTime + benchIntervalMs - 1, 1.0, 2.0, 0.5, 1.5, 1000.0, nil, nil})
		}
	}
	_, err := r.pool.CopyFrom(context.Background(), pgx.Identifier{r.tableName},
		[]string{"symbol", "open_time", "close_time", "open", "high", "low", "close", "volume_usdt", "trade_count", "taker_buy_volume_usdt"},
		pgx.CopyFromRows(rows))
	if err != nil {
		tb.Fatal(err)
	}
	if _, err := r.pool.Exec(context.Background(), "ANALYZE "+r.tableName); err != nil {
		tb.Fatal(err)
	}
	return layout
}

func benchSymbols(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("SYM%04d_USDT", i)
	}
	return out
}

func detectGapRanges(openTimes []int64, intervalMs int64) []GapRange {
	var gaps []GapRange
	for i := 0; i+1 < len(openTimes); i++ {
		if openTimes[i+1]-openTimes[i] > intervalMs {
			gaps = append(gaps, GapRange{After: openTimes[i], Before: openTimes[i+1]})
		}
	}
	return gaps
}

func perSymbolStates(ctx context.Context, r *CandlesRepo, symbols []string, window int) (map[string]SymbolState, error) {
	out := make(map[string]SymbolState, len(symbols))
	for _, symbol := range symbols {
		last, exists, err := r.GetLastOpenTime(ctx, symbol)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		count, err := r.CountBySymbol(ctx, symbol)
		if err != nil {
			return nil, err
		}
		if _, err := r.CountBySymbol(ctx, symbol); err != nil {
			return nil, err
		}
		first, _, err := r.GetFirstOpenTime(ctx, symbol)
		if err != nil {
			return nil, err
		}
		openTimes, err := r.GetOpenTimes(ctx, symbol, window)
		if err != nil {
			return nil, err
		}
		if _, _, err := r.GetLastOpenTime(ctx, symbol); err != nil {
			return nil, err
		}
		out[symbol] = SymbolState{Count: count, FirstOpenTime: first, LastOpenTime: last, Gaps: detectGapRanges(openTimes, benchIntervalMs)}
	}
	return out, nil
}

func TestSymbolStatesMatchesPerSymbolQueries(t *testing.T) {
	ctx := context.Background()
	r := realLayoutRepo(t, "candles_state_test")
	symbols := benchSymbols(40)
	last := int64(1_800_000_000_000) / benchIntervalMs * benchIntervalMs
	fillHistory(t, r, symbols[:35], 300, last, 3, 25, 42)
	for _, window := range []int{1, 2, 5, 150, 300, 400} {
		want, err := perSymbolStates(ctx, r, symbols, window)
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.SymbolStates(ctx, symbols, window, benchIntervalMs)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) {
			t.Fatalf("window=%d: got %d symbols, want %d", window, len(got), len(want))
		}
		for symbol, w := range want {
			g, ok := got[symbol]
			if !ok || g.Count != w.Count || g.FirstOpenTime != w.FirstOpenTime || g.LastOpenTime != w.LastOpenTime || !slices.Equal(g.Gaps, w.Gaps) {
				t.Fatalf("window=%d symbol=%s:\n got %+v\nwant %+v", window, symbol, g, w)
			}
		}
	}
}

func BenchmarkBackfillState(b *testing.B) {
	ctx := context.Background()
	const symbolsCount, window = 2082, 1440
	symbols := benchSymbols(symbolsCount)
	last := int64(1_800_000_000_000) / benchIntervalMs * benchIntervalMs
	r := realLayoutRepo(b, "candles_state_bench")
	fillHistory(b, r, symbols, window, last, 100, 500, 7)

	b.Run("per_symbol_queries", func(b *testing.B) {
		for b.Loop() {
			if _, err := perSymbolStates(ctx, r, symbols, window); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("single_query", func(b *testing.B) {
		for b.Loop() {
			if _, err := r.SymbolStates(ctx, symbols, window, benchIntervalMs); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func trimPerStatement(ctx context.Context, r *CandlesRepo, symbols []string, cutoffs []int64) error {
	query := fmt.Sprintf(`DELETE FROM %s WHERE symbol = $1 AND open_time < $2`, r.tableName)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	batch := &pgx.Batch{}
	for i, symbol := range symbols {
		batch.Queue(query, symbol, cutoffs[i])
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func BenchmarkCandleClose(b *testing.B) {
	ctx := context.Background()
	const symbolsCount, window, perStatement = 2082, 1440, 2
	symbols := benchSymbols(symbolsCount)
	start := int64(1_800_000_000_000) / benchIntervalMs * benchIntervalMs

	run := func(b *testing.B, table string, write func(r *CandlesRepo, candles []Candle, cutoffs []int64) error) {
		r := realLayoutRepo(b, table)
		fillHistory(b, r, symbols, window, start, 0, 0, 9)
		next := start
		for b.Loop() {
			next += benchIntervalMs
			candles := make([]Candle, len(symbols))
			cutoffs := make([]int64, len(symbols))
			for i, symbol := range symbols {
				candles[i] = Candle{Symbol: symbol, OpenTime: next, CloseTime: next + benchIntervalMs - 1, Open: 1, High: 2, Low: 0.5, Close: 1.5, VolumeUSDT: 1000}
				cutoffs[i] = next - int64(window-1)*benchIntervalMs
			}
			if err := write(r, candles, cutoffs); err != nil {
				b.Fatal(err)
			}
		}
	}

	b.Run("tiny_batches", func(b *testing.B) {
		run(b, "candles_close_tiny", func(r *CandlesRepo, candles []Candle, cutoffs []int64) error {
			for i := 0; i < len(candles); i += perStatement {
				end := min(i+perStatement, len(candles))
				if err := r.Upsert(ctx, candles[i:end]); err != nil {
					return err
				}
				syms := make([]string, 0, end-i)
				for _, c := range candles[i:end] {
					syms = append(syms, c.Symbol)
				}
				if err := trimPerStatement(ctx, r, syms, cutoffs[i:end]); err != nil {
					return err
				}
			}
			return nil
		})
	})
	b.Run("one_batch", func(b *testing.B) {
		run(b, "candles_close_batch", func(r *CandlesRepo, candles []Candle, cutoffs []int64) error {
			if err := r.Upsert(ctx, candles); err != nil {
				return err
			}
			syms := make([]string, len(candles))
			for i, c := range candles {
				syms[i] = c.Symbol
			}
			return r.TrimBeforeBatch(ctx, syms, cutoffs)
		})
	})
}

func TestDistinctSymbolsMatchesPlainDistinct(t *testing.T) {
	ctx := context.Background()
	r := realLayoutRepo(t, "candles_distinct_test")
	if got, err := r.DistinctSymbols(ctx); err != nil || len(got) != 0 {
		t.Fatalf("empty table: got %v, err %v", got, err)
	}
	symbols := benchSymbols(57)
	fillHistory(t, r, symbols, 3, int64(1_800_000_000_000)/benchIntervalMs*benchIntervalMs, 0, 0, 1)
	got, err := r.DistinctSymbols(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := r.pool.Query(ctx, "SELECT DISTINCT symbol FROM candles_distinct_test ORDER BY symbol")
	if err != nil {
		t.Fatal(err)
	}
	want, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("got %d symbols, want %d", len(got), len(want))
	}
}

func fillHourly(tb testing.TB, r *CandlesRepo, symbols []string, count int, lastOpenTime int64) {
	tb.Helper()
	const hour = int64(3600000)
	rows := make([][]any, 0, len(symbols)*count)
	for n, symbol := range symbols {
		for i := count - 1; i >= 0; i-- {
			ot := lastOpenTime - int64(i)*hour
			rows = append(rows, []any{symbol, ot, ot + hour - 1, float64(n + i), float64(n+i) + 2, float64(n+i) - 1, float64(n+i) + 1, float64(i), nil, nil})
		}
	}
	if _, err := r.pool.CopyFrom(context.Background(), pgx.Identifier{r.tableName},
		[]string{"symbol", "open_time", "close_time", "open", "high", "low", "close", "volume_usdt", "trade_count", "taker_buy_volume_usdt"},
		pgx.CopyFromRows(rows)); err != nil {
		tb.Fatal(err)
	}
	if _, err := r.pool.Exec(context.Background(), "ANALYZE "+r.tableName); err != nil {
		tb.Fatal(err)
	}
}

func TestGetRangeBySymbolsMatchesGetRange(t *testing.T) {
	ctx := context.Background()
	r := realLayoutRepo(t, "candles_range_test")
	const hour = int64(3600000)
	last := int64(1_800_000_000_000) / (24 * hour) * (24 * hour)
	symbols := benchSymbols(30)
	fillHourly(t, r, symbols[:25], 50, last)
	from, to := last-23*hour, last+hour
	got, err := r.GetRangeBySymbols(ctx, symbols, from, to)
	if err != nil {
		t.Fatal(err)
	}
	for _, symbol := range symbols {
		want, err := r.GetRange(ctx, symbol, from, to)
		if err != nil {
			t.Fatal(err)
		}
		g := got[symbol]
		if len(g) != len(want) {
			t.Fatalf("%s: got %d rows, want %d", symbol, len(g), len(want))
		}
		for i := range want {
			if g[i] != want[i] && !(g[i].OpenTime == want[i].OpenTime && g[i].Close == want[i].Close && g[i].VolumeUSDT == want[i].VolumeUSDT) {
				t.Fatalf("%s row %d: got %+v want %+v", symbol, i, g[i], want[i])
			}
		}
	}
}

func BenchmarkRollupRead(b *testing.B) {
	ctx := context.Background()
	const hour = int64(3600000)
	symbols := benchSymbols(2082)
	last := int64(1_800_000_000_000) / (24 * hour) * (24 * hour)
	r := realLayoutRepo(b, "candles_rollup_bench")
	fillHourly(b, r, symbols, 300, last)
	for _, bucket := range []int64{4, 24} {
		from, to := last-(bucket-1)*hour, last+hour
		b.Run(fmt.Sprintf("%dh/per_symbol", bucket), func(b *testing.B) {
			for b.Loop() {
				for _, symbol := range symbols {
					if _, err := r.GetRange(ctx, symbol, from, to); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
		b.Run(fmt.Sprintf("%dh/batched", bucket), func(b *testing.B) {
			for b.Loop() {
				if _, err := r.GetRangeBySymbols(ctx, symbols, from, to); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestTailStatesCountsRowsAfterBoundary(t *testing.T) {
	ctx := context.Background()
	r := realLayoutRepo(t, "candles_tail_test")
	last := int64(1_800_000_000_000) / benchIntervalMs * benchIntervalMs
	symbols := benchSymbols(3)
	fillHistory(t, r, symbols[:2], 10, last, 0, 0, 1)
	got, err := r.TailStates(ctx, symbols, []int64{last - 3*benchIntervalMs, last, last})
	if err != nil {
		t.Fatal(err)
	}
	if got[symbols[0]] != (TailState{Count: 3, LastOpenTime: last}) {
		t.Fatalf("tail of 3: %+v", got[symbols[0]])
	}
	if got[symbols[1]] != (TailState{}) || got[symbols[2]] != (TailState{}) {
		t.Fatalf("empty tails: %+v %+v", got[symbols[1]], got[symbols[2]])
	}
	if _, err := r.TailStates(ctx, symbols, []int64{1}); err == nil {
		t.Fatal("length mismatch must fail")
	}
}
