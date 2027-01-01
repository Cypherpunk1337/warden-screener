package main

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	"warden/services/levels/internal/config"
	"warden/services/levels/internal/database"
)

func benchXacts(b *testing.B, pool *pgxpool.Pool) int64 {
	var n int64
	if err := pool.QueryRow(context.Background(), `SELECT xact_commit + xact_rollback FROM pg_stat_database WHERE datname = current_database()`).Scan(&n); err != nil {
		b.Fatal(err)
	}
	return n
}

func BenchmarkCandleCloseMinute(b *testing.B) {
	if os.Getenv("DATABASE_URL") == "" || os.Getenv("NATS_URL") == "" {
		b.Skip("DATABASE_URL and NATS_URL are required")
	}
	pool := eqTestPool(b)
	nc, err := nats.Connect(os.Getenv("NATS_URL"))
	if err != nil {
		b.Fatal(err)
	}
	defer nc.Close()

	const symbolsCount, coldMinutes = 2082, 1000
	tfs, err := config.ParseTimeframes("1m:0.05:10:5,1h:0.2:2:1,4h:0.4:3:1,1d:0.6:1:1")
	if err != nil {
		b.Fatal(err)
	}
	trendTFs := []string{"1m"}
	ctx := context.Background()

	for _, mode := range []string{"legacy", "cached"} {
		exchange := "bench" + mode
		cfg := config.Config{
			Exchange: exchange, MarketType: "eq", WindowSize: 120, TrendWindowSize: 1000,
			TrendTolerancePct: 0.3, TrendMinPoints: 3, TrendZigzagPct: 2, TrendMaxPerSide: 3, TrendMinBars: 20,
		}
		for _, table := range []string{"levels", "trend_lines", "symbol_prices"} {
			if _, err := pool.Exec(ctx, "DELETE FROM "+table+" WHERE exchange = $1", exchange); err != nil {
				b.Fatal(err)
			}
		}
		prefix := "benchtest." + exchange
		subj := eventSubjects{confirmed: prefix + ".confirmed", touch: prefix + ".touch", broken: prefix + ".broken", removed: prefix + ".removed", trend: prefix + ".trend"}
		repo := database.NewLevelsRepo(pool)
		cache := newStateCache()
		ws := newWindowStore(cfg.WindowSize)
		trendWs := newWindowStore(cfg.TrendWindowSize)
		partials := newPartialStore()

		startMs := (int64(1_700_000_000_000) / 86_400_000) * 86_400_000
		symbolNames := make([]string, symbolsCount)
		series := make([][]eqCandle, symbolsCount)
		for i := range symbolNames {
			symbolNames[i] = fmt.Sprintf("S%04d", i)
			series[i] = eqSeries(rand.New(rand.NewSource(int64(i+1))), coldMinutes+2000, startMs)
		}

		sem := make(chan struct{}, 8)
		var wg sync.WaitGroup
		for i, s := range symbolNames {
			wg.Add(1)
			go func(i int, s string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				cold := series[i][:coldMinutes]
				byInterval := make(map[string][]candleResponse, len(tfs))
				for _, tf := range tfs {
					agg := eqAggregate(cold, tf.IntervalMs)
					byInterval[tf.Interval] = eqResponses(s, agg[max(0, len(agg)-coldStartLimit(cfg, tf, trendTFs)):])
				}
				if _, err := coldStartSymbol(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, s, &coldStartTimings{}, byInterval, nil, nil); err != nil {
					panic(err)
				}
			}(i, s)
		}
		wg.Wait()

		handle := newCandleClosedHandler(ctx, nc, cfg, repo, cache, ws, trendWs, partials, newPriceBuffer(), tfs, trendTFs, subj)
		minute := coldMinutes
		b.Run(mode, func(b *testing.B) {
			var xacts int64
			for b.Loop() {
				before := benchXacts(b, pool)
				for i, s := range symbolNames {
					if mode == "legacy" {
						cache.mu.Lock()
						cache.levels = make(map[string][]database.Level)
						cache.trend = make(map[string][]database.TrendLine)
						cache.mu.Unlock()
					}
					c := series[i][minute]
					handle(candleEvent{Symbol: s, Interval: "1m", OpenTime: c.openMs, CloseTime: c.openMs + 59_999, High: c.high, Low: c.low, Close: c.close})
				}
				minute++
				xacts += benchXacts(b, pool) - before
			}
			b.ReportMetric(float64(xacts)/float64(b.N), "xacts/op")
		})
		time.Sleep(100 * time.Millisecond)
	}
}
