package backfill

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"warden/services/candles/internal/binance"
	"warden/services/candles/internal/database"
)

func benchPool(b *testing.B, table string, conns int32) *pgxpool.Pool {
	b.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		b.Skip("DATABASE_URL is required for PostgreSQL integration checks")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		b.Fatal(err)
	}
	cfg.MaxConns = conns
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE UNLOGGED TABLE %s (LIKE public.candles_gate_spot_1m INCLUDING ALL)`, table)); err != nil {
		pool.Close()
		b.Fatal(err)
	}
	b.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DROP TABLE IF EXISTS "+table)
		pool.Close()
	})
	return pool
}

func reseed(b *testing.B, pool *pgxpool.Pool, table string, symbols []string, window int, lastOpenTime int64) {
	b.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, "TRUNCATE "+table); err != nil {
		b.Fatal(err)
	}
	if lastOpenTime == 0 {
		return
	}
	rows := make([][]any, 0, len(symbols)*window)
	for _, s := range symbols {
		for i := window - 1; i >= 0; i-- {
			ot := lastOpenTime - int64(i)*stateTestInterval
			rows = append(rows, []any{s, ot, ot + stateTestInterval - 1, 1.0, 2.0, 0.5, 1.5, 15.0, nil, nil})
		}
	}
	if _, err := pool.CopyFrom(ctx, pgx.Identifier{table},
		[]string{"symbol", "open_time", "close_time", "open", "high", "low", "close", "volume_usdt", "trade_count", "taker_buy_volume_usdt"},
		pgx.CopyFromRows(rows)); err != nil {
		b.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "VACUUM ANALYZE "+table); err != nil {
		b.Fatal(err)
	}
}

func BenchmarkBackfillAll(b *testing.B) {
	const symbolsCount, window = 2082, 1440
	symbols := make([]string, symbolsCount)
	history := make(map[string][]int64, symbolsCount)
	lastClosed := (time.Now().UnixMilli()/stateTestInterval - 1) * stateTestInterval
	for i := range symbols {
		symbols[i] = fmt.Sprintf("SYM%04d_USDT", i)
		history[symbols[i]] = span(lastClosed-int64(window+60)*stateTestInterval, lastClosed+120*stateTestInterval)
	}
	fake := &fakeExchange{history: history}
	srv := httptest.NewServer(http.HandlerFunc(fake.handler))
	b.Cleanup(srv.Close)
	client, err := binance.NewProxyClient(10*time.Second, 0, nil)
	if err != nil {
		b.Fatal(err)
	}
	cfg := ProxyFetchConfig{MaxParallel: 60, SlowCooldown: time.Millisecond, RateLimitCooldown: time.Millisecond, WeightLimitPerMin: 1_000_000_000, WeightSafetyRatio: 1, WeightCooldown: time.Millisecond}

	for _, scenario := range []struct {
		name     string
		lastSeed func() int64
	}{
		{"restart_tail", func() int64 { return (time.Now().UnixMilli()/stateTestInterval - 3) * stateTestInterval }},
		{"full", func() int64 { return 0 }},
	} {
		for _, mode := range []string{"per_symbol", "phased"} {
			b.Run(scenario.name+"/"+mode, func(b *testing.B) {
				table := fmt.Sprintf("candles_bfbench%s_x_1m", mode[:3])
				pool := benchPool(b, table, 4)
				repo := database.NewCandlesRepo(pool, "bfbench"+mode[:3], "x", "1m")
				ctx := context.Background()
				for b.Loop() {
					b.StopTimer()
					reseed(b, pool, table, symbols, window, scenario.lastSeed())
					bf := NewBinanceBackfill(client, srv.URL, cfg, repo, window, "1m", stateTestInterval)
					b.StartTimer()
					if mode == "per_symbol" {
						runParallel(ctx, symbols, cfg.MaxParallel, "bench", bf.BackfillSymbol)
					} else {
						bf.BackfillAll(ctx, symbols)
					}
				}
			})
		}
	}
}
