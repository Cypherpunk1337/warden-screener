package backfill

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"warden/services/candles/internal/binance"
	"warden/services/candles/internal/database"
)

const stateTestInterval = int64(60000)

type fakeExchange struct {
	history map[string][]int64
}

func (f *fakeExchange) handler(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	end := int64(1 << 62)
	if v := q.Get("endTime"); v != "" {
		end, _ = strconv.ParseInt(v, 10, 64)
	}
	lastClosed := (time.Now().UnixMilli()/stateTestInterval - 1) * stateTestInterval
	var selected []int64
	for _, t := range f.history[q.Get("symbol")] {
		if t <= end && t <= lastClosed {
			selected = append(selected, t)
		}
	}
	if len(selected) > limit {
		selected = selected[len(selected)-limit:]
	}
	rows := make([][]any, 0, len(selected))
	for _, t := range selected {
		rows = append(rows, []any{t, "1", "2", "0.5", "1.5", "10", t + stateTestInterval - 1, "15", 3, "5", "7", "0"})
	}
	_ = json.NewEncoder(w).Encode(rows)
}

func stateTestPool(t *testing.T, tables ...string) *pgxpool.Pool {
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
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		for _, table := range tables {
			if _, err := conn.Exec(ctx, fmt.Sprintf(`CREATE TEMP TABLE %s (LIKE public.candles_gate_spot_1m INCLUDING ALL)`, table)); err != nil {
				return err
			}
		}
		return nil
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func seedCandles(t *testing.T, repo *database.CandlesRepo, layout map[string][]int64) {
	t.Helper()
	var rows []database.Candle
	for symbol, times := range layout {
		for _, ot := range times {
			rows = append(rows, database.Candle{Symbol: symbol, OpenTime: ot, CloseTime: ot + stateTestInterval - 1, Open: 1, High: 2, Low: 0.5, Close: 1.5, VolumeUSDT: 15})
		}
	}
	if err := repo.Upsert(context.Background(), rows); err != nil {
		t.Fatal(err)
	}
}

func span(from, to int64, skip ...int64) []int64 {
	var out []int64
	for t := from; t <= to; t += stateTestInterval {
		if !slices.Contains(skip, t) {
			out = append(out, t)
		}
	}
	return out
}

func storedTimes(t *testing.T, repo *database.CandlesRepo, symbol string) []int64 {
	t.Helper()
	rows, err := repo.GetAllBySymbol(context.Background(), symbol)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]int64, len(rows))
	for i, r := range rows {
		out[i] = r.OpenTime
	}
	return out
}

func TestBackfillAllMatchesPerSymbolBackfill(t *testing.T) {
	const window = 60
	for attempt := 0; attempt < 3; attempt++ {
		startMinute := time.Now().UnixMilli() / stateTestInterval
		if time.Now().UnixMilli()%stateTestInterval > 50000 {
			time.Sleep(time.Duration(stateTestInterval-time.Now().UnixMilli()%stateTestInterval+500) * time.Millisecond)
			startMinute = time.Now().UnixMilli() / stateTestInterval
		}
		lastClosed := (startMinute - 1) * stateTestInterval

		exchangeHistory := map[string][]int64{}
		seeded := map[string][]int64{}
		symbols := []string{"EMPTY", "TAIL", "SHORT", "GAPPY", "STALE", "UPTODATE", "HOLES", "LISTED"}
		for _, s := range symbols {
			exchangeHistory[s] = span(lastClosed-200*stateTestInterval, lastClosed)
		}
		exchangeHistory["HOLES"] = span(lastClosed-200*stateTestInterval, lastClosed, lastClosed-10*stateTestInterval, lastClosed-11*stateTestInterval)
		exchangeHistory["LISTED"] = span(lastClosed-20*stateTestInterval, lastClosed)

		seeded["TAIL"] = span(lastClosed-80*stateTestInterval, lastClosed-5*stateTestInterval)
		seeded["SHORT"] = span(lastClosed-30*stateTestInterval, lastClosed-3*stateTestInterval)
		seeded["GAPPY"] = span(lastClosed-70*stateTestInterval, lastClosed, lastClosed-20*stateTestInterval, lastClosed-21*stateTestInterval, lastClosed-40*stateTestInterval)
		seeded["STALE"] = span(lastClosed-190*stateTestInterval, lastClosed-120*stateTestInterval)
		seeded["UPTODATE"] = span(lastClosed-(window+5)*stateTestInterval, lastClosed)
		seeded["HOLES"] = span(lastClosed-70*stateTestInterval, lastClosed-12*stateTestInterval)
		seeded["LISTED"] = span(lastClosed-5*stateTestInterval, lastClosed-2*stateTestInterval)

		fake := &fakeExchange{history: exchangeHistory}
		srv := httptest.NewServer(http.HandlerFunc(fake.handler))
		client, err := binance.NewProxyClient(5*time.Second, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		cfg := ProxyFetchConfig{MaxParallel: 4, MaxRetries: 0, SlowCooldown: time.Millisecond, RateLimitCooldown: time.Millisecond, WeightLimitPerMin: 1_000_000, WeightSafetyRatio: 1, WeightCooldown: time.Millisecond}

		pool := stateTestPool(t, "candles_stateold_x_1m", "candles_statenew_x_1m")
		oldRepo := database.NewCandlesRepo(pool, "stateold", "x", "1m")
		newRepo := database.NewCandlesRepo(pool, "statenew", "x", "1m")
		seedCandles(t, oldRepo, seeded)
		seedCandles(t, newRepo, seeded)

		ctx := context.Background()
		oldBackfill := NewBinanceBackfill(client, srv.URL, cfg, oldRepo, window, "1m", stateTestInterval)
		runParallel(ctx, symbols, cfg.MaxParallel, "old", oldBackfill.BackfillSymbol)
		newBackfill := NewBinanceBackfill(client, srv.URL, cfg, newRepo, window, "1m", stateTestInterval)
		newBackfill.BackfillAll(ctx, symbols)
		srv.Close()

		if time.Now().UnixMilli()/stateTestInterval != startMinute {
			continue
		}
		for _, s := range symbols {
			want := storedTimes(t, oldRepo, s)
			got := storedTimes(t, newRepo, s)
			if !slices.Equal(want, got) {
				t.Fatalf("symbol %s differs:\n old(%d)=%v\n new(%d)=%v", s, len(want), want, len(got), got)
			}
			if len(want) == 0 {
				t.Fatalf("symbol %s: nothing stored", s)
			}
		}
		return
	}
	t.Fatal("minute boundary crossed in every attempt")
}
