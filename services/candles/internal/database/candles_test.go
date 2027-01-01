package database

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func candleTestRepo(t testing.TB) *CandlesRepo {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL is required for PostgreSQL integration checks")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	cfg.MinConns = 0
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `CREATE TEMP TABLE candles_upsert_test (
   symbol text NOT NULL, open_time bigint NOT NULL CHECK (open_time >= 0), close_time bigint NOT NULL,
   open double precision NOT NULL, high double precision NOT NULL, low double precision NOT NULL,
   close double precision NOT NULL, volume_usdt double precision NOT NULL,
   trade_count bigint, taker_buy_volume_usdt double precision, PRIMARY KEY (symbol, open_time))`)
		return err
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return &CandlesRepo{pool: pool, tableName: "candles_upsert_test"}
}

func TestUpsertBatch(t *testing.T) {
	r := candleTestRepo(t)
	ctx := context.Background()
	count, buy := int64(7), float64(12)
	initial := Candle{Symbol: "TEST", OpenTime: 60, CloseTime: 119, Open: 1, High: 4, Low: 1, Close: 3, VolumeUSDT: 20, TradeCount: &count, TakerBuyVolumeUSDT: &buy}
	changed := initial
	changed.Close = 4
	changed.TradeCount, changed.TakerBuyVolumeUSDT = nil, nil
	if err := r.Upsert(ctx, []Candle{initial, changed}); err != nil {
		t.Fatal(err)
	}
	rows, err := r.GetAllBySymbol(ctx, "TEST")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Close != 4 || rows[0].TradeCount == nil || *rows[0].TradeCount != count || rows[0].TakerBuyVolumeUSDT == nil || *rows[0].TakerBuyVolumeUSDT != buy {
		t.Fatalf("unexpected duplicate merge: %+v", rows)
	}
	zeroCount, zeroBuy := int64(0), float64(0)
	changed.TradeCount, changed.TakerBuyVolumeUSDT = &zeroCount, &zeroBuy
	second := initial
	second.OpenTime = 120
	if err := r.Upsert(ctx, []Candle{changed, second}); err != nil {
		t.Fatal(err)
	}
	rows, err = r.GetAllBySymbol(ctx, "TEST")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].TradeCount == nil || *rows[0].TradeCount != 0 || rows[0].TakerBuyVolumeUSDT == nil || *rows[0].TakerBuyVolumeUSDT != 0 {
		t.Fatalf("zero fields not applied: %+v", rows)
	}
	changed.Close = 99
	invalid := initial
	invalid.OpenTime = -1
	if err := r.Upsert(ctx, []Candle{changed, invalid}); err == nil {
		t.Fatal("expected constraint error")
	}
	rows, err = r.GetAllBySymbol(ctx, "TEST")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Close != 4 {
		t.Fatalf("failed batch was not rolled back: %+v", rows)
	}
	if err := r.Upsert(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.Upsert(ctx, []Candle{initial}); err != nil {
		t.Fatalf("connection not reusable after failure: %v", err)
	}
}

func TestUpsertUnchangedPreservesTuple(t *testing.T) {
	r := candleTestRepo(t)
	ctx := context.Background()
	count := int64(7)
	c := Candle{Symbol: "TEST", OpenTime: 1, CloseTime: 2, TradeCount: &count}
	if err := r.Upsert(ctx, []Candle{c}); err != nil {
		t.Fatal(err)
	}
	var before, after string
	if err := r.pool.QueryRow(ctx, "SELECT xmin::text FROM candles_upsert_test").Scan(&before); err != nil {
		t.Fatal(err)
	}
	c.TradeCount = nil
	if err := r.Upsert(ctx, []Candle{c}); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, "SELECT xmin::text FROM candles_upsert_test").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatalf("unchanged candle rewritten: %s -> %s", before, after)
	}
	c.Close = 3
	if err := r.Upsert(ctx, []Candle{c}); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, "SELECT xmin::text FROM candles_upsert_test").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Fatal("changed candle not updated")
	}
}

func BenchmarkUpsert(b *testing.B) {
	for _, size := range []int{1, 1000} {
		for _, mode := range []string{"sequential", "batch"} {
			b.Run(fmt.Sprintf("%d/%s", size, mode), func(b *testing.B) {
				r := candleTestRepo(b)
				ctx := context.Background()
				candles := make([]Candle, size)
				for i := range candles {
					candles[i] = Candle{Symbol: "BENCH", OpenTime: int64(i), CloseTime: int64(i + 1), Open: 1, High: 2, Low: 1, Close: 2, VolumeUSDT: 3}
				}
				if err := r.Upsert(ctx, candles); err != nil {
					b.Fatal(err)
				}
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					var err error
					if mode == "sequential" {
						err = upsertSequential(r, ctx, candles)
					} else {
						err = r.Upsert(ctx, candles)
					}
					if err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func upsertSequential(r *CandlesRepo, ctx context.Context, candles []Candle) error {
	if len(candles) == 0 {
		return nil
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	query := fmt.Sprintf(`
		INSERT INTO %s (symbol, open_time, close_time, open, high, low, close, volume_usdt, trade_count, taker_buy_volume_usdt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (symbol, open_time)
		DO UPDATE SET close_time = $3, open = $4, high = $5, low = $6, close = $7, volume_usdt = $8,
			trade_count = COALESCE($9, %s.trade_count),
			taker_buy_volume_usdt = COALESCE($10, %s.taker_buy_volume_usdt)
	`, r.tableName, r.tableName, r.tableName)

	for _, c := range candles {
		_, err := tx.Exec(ctx, query, c.Symbol, c.OpenTime, c.CloseTime, c.Open, c.High, c.Low, c.Close, c.VolumeUSDT, c.TradeCount, c.TakerBuyVolumeUSDT)
		if err != nil {
			return fmt.Errorf("upsert candle %s %d: %w", c.Symbol, c.OpenTime, err)
		}
	}

	return tx.Commit(ctx)
}

func TestGetOpenTimesKeepsLatestWindow(t *testing.T) {
	r := candleTestRepo(t)
	ctx := context.Background()
	input := []Candle{{Symbol: "TEST", OpenTime: 1}, {Symbol: "TEST", OpenTime: 100}, {Symbol: "TEST", OpenTime: 101}, {Symbol: "OTHER", OpenTime: 200}}
	if err := r.Upsert(ctx, input); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetOpenTimes(ctx, "TEST", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != 100 || got[1] != 101 {
		t.Fatalf("unexpected retained window: %v", got)
	}
}

func TestTrimBeforeKeepsCandlesFromCutoff(t *testing.T) {
	r := candleTestRepo(t)
	ctx := context.Background()
	var rows []Candle
	for i := int64(1); i <= 5; i++ {
		rows = append(rows, Candle{Symbol: "TEST", OpenTime: i, CloseTime: i})
	}
	if err := r.Upsert(ctx, rows); err != nil {
		t.Fatal(err)
	}
	if err := r.TrimBefore(ctx, "TEST", 3); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetAllBySymbol(ctx, "TEST")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].OpenTime != 3 || got[2].OpenTime != 5 {
		t.Fatalf("wrong retained window: %+v", got)
	}
	if err := r.TrimBefore(ctx, "TEST", 5); err != nil {
		t.Fatal(err)
	}
	got, err = r.GetAllBySymbol(ctx, "TEST")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].OpenTime != 5 {
		t.Fatalf("wrong single-candle window: %+v", got)
	}
}

func TestTrimBeforeLeavesGappedHistoryShorterThanWindow(t *testing.T) {
	r := candleTestRepo(t)
	ctx := context.Background()
	times := []int64{1, 2, 9, 10, 40, 41, 42}
	var rows []Candle
	for _, openTime := range times {
		rows = append(rows, Candle{Symbol: "TEST", OpenTime: openTime, CloseTime: openTime})
	}
	if err := r.Upsert(ctx, rows); err != nil {
		t.Fatal(err)
	}
	if err := r.TrimBefore(ctx, "TEST", 42-int64(7-1)); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetAllBySymbol(ctx, "TEST")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].OpenTime != 40 || got[2].OpenTime != 42 {
		t.Fatalf("gapped history must keep only candles inside the time window: %+v", got)
	}
}

func TestTrimBeforeBatchMatchesPerSymbol(t *testing.T) {
	ctx := context.Background()
	layouts := map[string][]int64{
		"DENSE":   {1, 2, 3, 4, 5, 6, 7},
		"GAPPED":  {1, 2, 9, 10, 40, 41, 42},
		"SHORT":   {5, 6},
		"SINGLE":  {99},
		"SPARSE1": {3, 300, 3000},
	}
	symbols := []string{"DENSE", "GAPPED", "SHORT", "SINGLE", "SPARSE1"}
	lastOpenTimes := map[string]int64{"DENSE": 7, "GAPPED": 42, "SHORT": 6, "SINGLE": 99, "SPARSE1": 3000}

	for _, window := range []int{1, 2, 3, 7, 50} {
		perSymbol := candleTestRepo(t)
		batched := candleTestRepo(t)

		for _, repo := range []*CandlesRepo{perSymbol, batched} {
			var rows []Candle
			for symbol, times := range layouts {
				for _, openTime := range times {
					rows = append(rows, Candle{Symbol: symbol, OpenTime: openTime, CloseTime: openTime})
				}
			}
			if err := repo.Upsert(ctx, rows); err != nil {
				t.Fatal(err)
			}
		}

		cutoffs := make([]int64, len(symbols))
		for i, symbol := range symbols {
			cutoffs[i] = lastOpenTimes[symbol] - int64(window-1)
			if err := perSymbol.TrimBefore(ctx, symbol, cutoffs[i]); err != nil {
				t.Fatal(err)
			}
		}
		if err := batched.TrimBeforeBatch(ctx, symbols, cutoffs); err != nil {
			t.Fatal(err)
		}

		for _, symbol := range symbols {
			want, err := perSymbol.GetAllBySymbol(ctx, symbol)
			if err != nil {
				t.Fatal(err)
			}
			got, err := batched.GetAllBySymbol(ctx, symbol)
			if err != nil {
				t.Fatal(err)
			}
			if len(want) != len(got) {
				t.Fatalf("window=%d symbol=%s: got %d rows, want %d", window, symbol, len(got), len(want))
			}
			for i := range want {
				if want[i].OpenTime != got[i].OpenTime {
					t.Fatalf("window=%d symbol=%s row=%d: got open_time %d, want %d", window, symbol, i, got[i].OpenTime, want[i].OpenTime)
				}
			}
		}
	}
}

func TestTrimBeforeBatchRejectsMismatchAndEmptyInput(t *testing.T) {
	r := candleTestRepo(t)
	ctx := context.Background()
	if err := r.TrimBeforeBatch(ctx, []string{"TEST"}, nil); err == nil {
		t.Fatal("accepted mismatched symbols and cutoffs")
	}
	if err := r.TrimBeforeBatch(ctx, nil, nil); err != nil {
		t.Fatalf("empty symbol list must be a no-op: %v", err)
	}
}

func TestGetLastPricesBySymbolsMatchesGetLastN(t *testing.T) {
	r := candleTestRepo(t)
	ctx := context.Background()
	layouts := map[string][]int64{
		"DENSE":  {1, 2, 3, 4, 5, 6, 7},
		"GAPPED": {1, 2, 9, 10, 40},
		"SINGLE": {99},
	}
	var rows []Candle
	for symbol, times := range layouts {
		for _, openTime := range times {
			rows = append(rows, Candle{Symbol: symbol, OpenTime: openTime, CloseTime: openTime, High: float64(openTime) + 1, Low: float64(openTime) - 1, Close: float64(openTime)})
		}
	}
	if err := r.Upsert(ctx, rows); err != nil {
		t.Fatal(err)
	}
	symbols := []string{"DENSE", "GAPPED", "SINGLE", "MISSING"}
	for _, limit := range []int{1, 3, 50} {
		batch, err := r.GetLastPricesBySymbols(ctx, symbols, limit)
		if err != nil {
			t.Fatal(err)
		}
		for _, symbol := range symbols {
			want, err := r.GetLastN(ctx, symbol, limit)
			if err != nil {
				t.Fatal(err)
			}
			got := batch[symbol]
			if len(got) != len(want) {
				t.Fatalf("limit=%d symbol=%s: got %d candles, want %d", limit, symbol, len(got), len(want))
			}
			for i := range want {
				if got[i].OpenTime != want[i].OpenTime || got[i].High != want[i].High || got[i].Low != want[i].Low || got[i].Close != want[i].Close {
					t.Fatalf("limit=%d symbol=%s row=%d: got %+v, want %+v", limit, symbol, i, got[i], want[i])
				}
			}
		}
	}
}
