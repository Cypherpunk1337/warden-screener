package database

import (
	"context"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func tempPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL is required for PostgreSQL integration checks")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns, cfg.MinConns = 1, 0
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		if _, err := c.Exec(ctx, `CREATE TEMP TABLE metrics (LIKE public.metrics INCLUDING ALL)`); err != nil {
			return err
		}
		_, err := c.Exec(ctx, `CREATE TEMP TABLE window_minutes (LIKE public.window_minutes INCLUDING ALL)`)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestUpsertCandleMetricsBatchKeepsStoredValuesForNulls(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool := tempPool(t, ctx)
	repo := NewMetricsRepo(pool)
	f := func(v float64) *float64 { return &v }
	first := time.Now().Add(-time.Minute).UTC().Truncate(time.Microsecond)
	second := time.Now().UTC().Truncate(time.Microsecond)

	if err := repo.UpsertCandleMetricsBatch(ctx, "ex", "mk", []CandleMetric{
		{Symbol: "A", NATR: f(1), NATR1m30: f(2), NATR5m14: f(3), Correlation: f(0.5), Range5m: f(4), UpdatedAt: first},
		{Symbol: "B", NATR: f(10), UpdatedAt: first},
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpsertCandleMetricsBatch(ctx, "ex", "mk", []CandleMetric{
		{Symbol: "A", NATR: f(1.5), Range5m: f(5), UpdatedAt: second},
	}); err != nil {
		t.Fatal(err)
	}

	var natr, natr1m30, natr5m14, corr, rng float64
	var updated time.Time
	if err := pool.QueryRow(ctx, `SELECT natr, natr_1m_30, natr_5m_14, correlation, range_5m, candle_updated_at FROM metrics WHERE symbol = 'A'`).
		Scan(&natr, &natr1m30, &natr5m14, &corr, &rng, &updated); err != nil {
		t.Fatal(err)
	}
	if natr != 1.5 || natr1m30 != 2 || natr5m14 != 3 || corr != 0.5 || rng != 5 || !updated.Equal(second) {
		t.Fatalf("unexpected row: natr=%v natr1m30=%v natr5m14=%v corr=%v range=%v updated=%v", natr, natr1m30, natr5m14, corr, rng, updated)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM metrics`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("expected 2 rows, got %d", count)
	}
}

func TestWindowMinutesSaveUpserts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool := tempPool(t, ctx)
	repo := NewWindowMinutesRepo(pool, "ex", "mk")

	rows := []WindowMinute{
		{Symbol: "A", Minute: 100, VolumeUSD: 10, BuyUSD: 6, SellUSD: 4, TradeCount: 3, MaxTradeUSD: 5, MaxIsBuy: true, Open: 1, High: 2, Low: 0.5, Close: 1.5},
		{Symbol: "B", Minute: 100, VolumeUSD: 20, BuyUSD: 5, SellUSD: 15, TradeCount: 7, MaxTradeUSD: 9, MaxIsBuy: false, Open: 3, High: 4, Low: 2, Close: 2.5},
	}
	if err := repo.Save(ctx, rows); err != nil {
		t.Fatal(err)
	}
	rows[0].VolumeUSD, rows[0].MaxIsBuy = 11, false
	if err := repo.Save(ctx, rows[:1]); err != nil {
		t.Fatal(err)
	}

	got, err := repo.LoadSince(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(got))
	}
	for _, m := range got {
		want := rows[0]
		if m.Symbol == "B" {
			want = rows[1]
		}
		if m != want {
			t.Fatalf("row mismatch:\n got %+v\nwant %+v", m, want)
		}
	}
}

func TestConcurrentMetricsBatchesDoNotDeadlock(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL is required for PostgreSQL integration checks")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := NewMetricsRepo(pool)
	exchange, market := "deadlocktest", "x"
	defer pool.Exec(context.Background(), `DELETE FROM metrics WHERE exchange = $1`, exchange)

	symbols := make([]string, 300)
	for i := range symbols {
		symbols[i] = "S" + strconv.Itoa(i)
	}
	shuffled := func(seed int) []string {
		out := slices.Clone(symbols)
		r := rand.New(rand.NewPCG(uint64(seed), 7))
		r.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
		return out
	}
	errs := make(chan error, 200)
	var wg sync.WaitGroup
	for round := range 50 {
		wg.Add(2)
		go func(seed int) {
			defer wg.Done()
			rows := make([]TickerMetric, 0, len(symbols))
			for _, s := range shuffled(seed) {
				rows = append(rows, TickerMetric{Symbol: s, Volume24hUSDT: float64(seed), Change24hPct: float64(seed)})
			}
			if err := repo.UpsertTickerMetricsBatch(ctx, exchange, market, rows); err != nil {
				errs <- err
			}
		}(round)
		go func(seed int) {
			defer wg.Done()
			v := float64(seed)
			rows := make([]CandleMetric, 0, len(symbols))
			for _, s := range shuffled(seed + 1000) {
				rows = append(rows, CandleMetric{Symbol: s, NATR: &v, UpdatedAt: time.Now()})
			}
			if err := repo.UpsertCandleMetricsBatch(ctx, exchange, market, rows); err != nil {
				errs <- err
			}
		}(round)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}
