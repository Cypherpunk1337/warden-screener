package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net/url"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/nats-io/nats.go"
	"github.com/pressly/goose/v3"

	"warden/services/levels/internal/config"
	"warden/services/levels/internal/database"
	"warden/services/levels/internal/database/migrations"
)

const eqTestDatabase = "levels_eqtest"

func eqTestPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL is required for PostgreSQL integration checks")
	}
	admin, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	var exists bool
	if err := admin.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)`, eqTestDatabase).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if !exists {
		if _, err := admin.Exec(context.Background(), "CREATE DATABASE "+eqTestDatabase); err != nil {
			t.Fatal(err)
		}
	}
	admin.Close(context.Background())

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + eqTestDatabase
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(db, "."); err != nil {
		t.Fatal(err)
	}
	db.Close()

	pool, err := pgxpool.New(context.Background(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type eqCandle struct {
	openMs int64
	high   float64
	low    float64
	close  float64
}

func eqSeries(rng *rand.Rand, minutes int, startMs int64) []eqCandle {
	out := make([]eqCandle, minutes)
	price := 100.0
	for i := range out {
		open := price
		price *= 1 + rng.NormFloat64()*0.004
		hi := math.Max(open, price) * (1 + rng.Float64()*0.002)
		lo := math.Min(open, price) * (1 - rng.Float64()*0.002)
		out[i] = eqCandle{openMs: startMs + int64(i)*60_000, high: hi, low: lo, close: price}
	}
	return out
}

func eqAggregate(minutes []eqCandle, intervalMs int64) []eqCandle {
	var out []eqCandle
	for _, c := range minutes {
		bucket := c.openMs - c.openMs%intervalMs
		if len(out) == 0 || out[len(out)-1].openMs != bucket {
			out = append(out, eqCandle{openMs: bucket, high: c.high, low: c.low, close: c.close})
			continue
		}
		last := &out[len(out)-1]
		last.high = math.Max(last.high, c.high)
		last.low = math.Min(last.low, c.low)
		last.close = c.close
	}
	return out
}

func eqResponses(symbol string, candles []eqCandle) []candleResponse {
	out := make([]candleResponse, len(candles))
	for i, c := range candles {
		out[i] = candleResponse{Symbol: symbol, OpenTime: c.openMs, High: c.high, Low: c.low, Close: c.close}
	}
	return out
}

type eqRecorder struct {
	mu     sync.Mutex
	events []string
}

func eqNormalize(subject string, data []byte) string {
	var v map[string]any
	if err := json.Unmarshal(data, &v); err != nil {
		return subject + " " + string(data)
	}
	delete(v, "exchange")
	if lines, ok := v["lines"].([]any); ok {
		for _, l := range lines {
			m := l.(map[string]any)
			delete(m, "exchange")
			delete(m, "id")
		}
		sort.Slice(lines, func(i, j int) bool {
			a, _ := json.Marshal(lines[i])
			b, _ := json.Marshal(lines[j])
			return string(a) < string(b)
		})
	}
	out, _ := json.Marshal(v)
	return subject[strings.LastIndex(subject, ".")+1:] + " " + string(out)
}

type eqRun struct {
	events   []string
	levels   []string
	trend    []string
	cache    *stateCache
	exchange string
}

func eqExecute(t *testing.T, pool *pgxpool.Pool, nc *nats.Conn, exchange string, legacy bool) eqRun {
	t.Helper()
	ctx := context.Background()
	for _, table := range []string{"levels", "trend_lines", "symbol_prices"} {
		if _, err := pool.Exec(ctx, "DELETE FROM "+table+" WHERE exchange = $1", exchange); err != nil {
			t.Fatal(err)
		}
	}

	tfs, err := config.ParseTimeframes("1m:0.05:10:5,15m:0.2:2:1,1h:0.4:3:1")
	if err != nil {
		t.Fatal(err)
	}
	trendTFs := []string{"1m"}
	cfg := config.Config{
		Exchange: exchange, MarketType: "eq", WindowSize: 120, TrendWindowSize: 400,
		TrendTolerancePct: 0.3, TrendMinPoints: 3, TrendZigzagPct: 1, TrendMaxPerSide: 3, TrendMinBars: 20,
	}
	prefix := "eqtest." + exchange
	subj := eventSubjects{confirmed: prefix + ".confirmed", touch: prefix + ".touch", broken: prefix + ".broken", removed: prefix + ".removed", trend: prefix + ".trend"}

	rec := &eqRecorder{}
	done := make(chan struct{})
	sub, err := nc.Subscribe(prefix+".>", func(msg *nats.Msg) {
		if msg.Subject == prefix+".done" {
			close(done)
			return
		}
		rec.mu.Lock()
		rec.events = append(rec.events, eqNormalize(msg.Subject, msg.Data))
		rec.mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Unsubscribe()
	if err := nc.Flush(); err != nil {
		t.Fatal(err)
	}

	repo := database.NewLevelsRepo(pool)
	cache := newStateCache()
	reset := func() {
		if legacy {
			cache.mu.Lock()
			cache.levels = make(map[string][]database.Level)
			cache.trend = make(map[string][]database.TrendLine)
			cache.mu.Unlock()
		}
	}
	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	partials := newPartialStore()
	prices := newPriceBuffer()

	const coldMinutes, liveMinutes = 1800, 1500
	startMs := int64(1_700_000_000_000) / 3_600_000 * 3_600_000
	symbolNames := []string{"AAA", "BBB", "CCC", "DDD", "EEE"}
	series := make(map[string][]eqCandle, len(symbolNames))
	for i, s := range symbolNames {
		series[s] = eqSeries(rand.New(rand.NewSource(int64(i+1))), coldMinutes+liveMinutes, startMs)
	}

	stored, storedTrend, err := loadStoredState(ctx, cfg, repo, symbolNames)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range symbolNames {
		reset()
		cold := series[s][:coldMinutes]
		byInterval := make(map[string][]candleResponse, len(tfs))
		for _, tf := range tfs {
			agg := eqAggregate(cold, tf.IntervalMs)
			if last := agg[len(agg)-1]; last.openMs+tf.IntervalMs > cold[len(cold)-1].openMs+60_000 {
				agg = agg[:len(agg)-1]
			}
			byInterval[tf.Interval] = eqResponses(s, agg[max(0, len(agg)-coldStartLimit(cfg, tf, trendTFs)):])
		}
		if _, err := coldStartSymbol(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, s, &coldStartTimings{}, byInterval, groupLevelsByTimeframe(stored[s]), groupTrendByTimeframe(storedTrend[s])); err != nil {
			t.Fatal(err)
		}
	}

	handle := newCandleClosedHandler(ctx, nc, cfg, repo, cache, ws, trendWs, partials, prices, tfs, trendTFs, subj)
	for m := coldMinutes; m < coldMinutes+liveMinutes; m++ {
		for _, s := range symbolNames {
			c := series[s][m]
			reset()
			handle(candleEvent{Symbol: s, Interval: "1m", OpenTime: c.openMs, CloseTime: c.openMs + 59_999, High: c.high, Low: c.low, Close: c.close})
			for _, tf := range tfs[1:] {
				if (c.openMs+60_000)%tf.IntervalMs != 0 {
					continue
				}
				agg := eqAggregate(series[s][:m+1], tf.IntervalMs)
				bar := agg[len(agg)-1]
				reset()
				handle(candleEvent{Symbol: s, Interval: tf.Interval, OpenTime: bar.openMs, CloseTime: bar.openMs + tf.IntervalMs - 1, High: bar.high, Low: bar.low, Close: bar.close})
			}
		}
	}

	if err := nc.Publish(prefix+".done", nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("timeout waiting for events")
	}

	run := eqRun{cache: cache, exchange: exchange}
	rec.mu.Lock()
	run.events = rec.events
	rec.mu.Unlock()
	run.levels = eqDumpLevels(t, pool, exchange)
	run.trend = eqDumpTrend(t, pool, exchange)
	return run
}

func eqDumpLevels(t *testing.T, pool *pgxpool.Pool, exchange string) []string {
	rows, err := pool.Query(context.Background(), `
		SELECT symbol, timeframe, side, price, level_timestamp, touch_count, touches, breakout, breakout_timestamp
		FROM levels WHERE exchange = $1 ORDER BY symbol, timeframe, side, level_timestamp`, exchange)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var symbol, tf, side string
		var price float64
		var ts time.Time
		var touchCount int
		var touches []time.Time
		var breakout bool
		var bts *time.Time
		if err := rows.Scan(&symbol, &tf, &side, &price, &ts, &touchCount, &touches, &breakout, &bts); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprint(symbol, tf, side, price, ts.UnixMilli(), touchCount, touches, breakout, bts))
	}
	return out
}

func eqDumpTrend(t *testing.T, pool *pgxpool.Pool, exchange string) []string {
	rows, err := pool.Query(context.Background(), `
		SELECT symbol, timeframe, side, slope, start_time, start_price, end_time, end_price, touch_count, touches, touch_prices
		FROM trend_lines WHERE exchange = $1 ORDER BY symbol, timeframe, side, start_time, end_time, slope`, exchange)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var symbol, tf, side string
		var slope, sp, ep float64
		var st, et time.Time
		var tc int
		var touches []time.Time
		var tp []float64
		if err := rows.Scan(&symbol, &tf, &side, &slope, &st, &sp, &et, &ep, &tc, &touches, &tp); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprint(symbol, tf, side, slope, st.UnixMilli(), sp, et.UnixMilli(), ep, tc, touches, tp))
	}
	return out
}

func eqCheckCacheMatchesDB(t *testing.T, pool *pgxpool.Pool, run eqRun) {
	t.Helper()
	repo := database.NewLevelsRepo(pool)
	ctx := context.Background()
	checked := 0
	for key, cached := range run.cache.levels {
		parts := strings.SplitN(key, "|", 2)
		fromDB, err := repo.LoadLevels(ctx, run.exchange, "eq", parts[0], parts[1])
		if err != nil {
			t.Fatal(err)
		}
		a := slices.Clone(cached)
		b := slices.Clone(fromDB)
		for _, s := range [][]database.Level{a, b} {
			sort.Slice(s, func(i, j int) bool { return s[i].ID < s[j].ID })
		}
		if len(a) != len(b) {
			t.Fatalf("cache %s: %d levels, db %d", key, len(a), len(b))
		}
		for i := range a {
			if a[i].ID != b[i].ID || !database.LevelUnchanged(a[i], b[i]) || a[i].Side != b[i].Side {
				t.Fatalf("cache %s: level %d differs from db\ncache %+v\ndb    %+v", key, a[i].ID, a[i], b[i])
			}
		}
		checked++
	}
	for key, cached := range run.cache.trend {
		parts := strings.SplitN(key, "|", 2)
		fromDB, err := repo.LoadTrendLines(ctx, run.exchange, "eq", parts[0], parts[1])
		if err != nil {
			t.Fatal(err)
		}
		ids, ok := matchStoredTrendLinesForTest(fromDB, cached)
		if !ok {
			t.Fatalf("cache %s: trend lines differ from db", key)
		}
		for i := range ids {
			if ids[i] != cached[i].ID {
				t.Fatalf("cache %s: trend line id %d, db %d", key, cached[i].ID, ids[i])
			}
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("cache is empty")
	}
}

func matchStoredTrendLinesForTest(stored, lines []database.TrendLine) ([]int64, bool) {
	if len(stored) != len(lines) {
		return nil, false
	}
	ids := make([]int64, len(lines))
	used := make([]bool, len(stored))
	for i, l := range lines {
		found := -1
		for j, s := range stored {
			if used[j] || s.ID != l.ID {
				continue
			}
			if !reflect.DeepEqual(eqTrendKey(s), eqTrendKey(l)) {
				return nil, false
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

func eqTrendKey(l database.TrendLine) string {
	touches := make([]int64, len(l.Touches))
	for i, tm := range l.Touches {
		touches[i] = tm.UnixMilli()
	}
	return fmt.Sprint(l.Side, l.Slope, l.StartTime.UnixMilli(), l.StartPrice, l.EndTime.UnixMilli(), l.EndPrice, l.TouchCount, touches, l.TouchPrices)
}

func eqRunKey(e string) string {
	var v map[string]any
	_ = json.Unmarshal([]byte(e[strings.Index(e, " ")+1:]), &v)
	return fmt.Sprint(e[:strings.Index(e, " ")], v["symbol"], v["timeframe"])
}

func eqSortRuns(events []string) []string {
	out := slices.Clone(events)
	for i := 0; i < len(out); {
		j := i + 1
		for j < len(out) && eqRunKey(out[j]) == eqRunKey(out[i]) {
			j++
		}
		sort.Strings(out[i:j])
		i = j
	}
	return out
}

func TestStateCacheMatchesDatabaseReads(t *testing.T) {
	pool := eqTestPool(t)
	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		t.Skip("NATS_URL is required")
	}
	nc, err := nats.Connect(natsURL)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	legacy := eqExecute(t, pool, nc, "eqlegacy", true)
	cached := eqExecute(t, pool, nc, "eqcache", false)

	kinds := map[string]int{}
	for _, e := range legacy.events {
		kinds[e[:strings.Index(e, " ")]]++
	}
	t.Logf("events=%d kinds=%v levels=%d trend=%d", len(legacy.events), kinds, len(legacy.levels), len(legacy.trend))
	for _, k := range []string{"confirmed", "touch", "broken", "removed", "trend"} {
		if kinds[k] == 0 {
			t.Fatalf("scenario produced no %s events", k)
		}
	}

	legacy.events = eqSortRuns(legacy.events)
	cached.events = eqSortRuns(cached.events)
	if len(legacy.events) != len(cached.events) {
		t.Fatalf("events: legacy %d, cached %d", len(legacy.events), len(cached.events))
	}
	for i := range legacy.events {
		if legacy.events[i] != cached.events[i] {
			t.Fatalf("event %d differs\nlegacy %s\ncached %s", i, legacy.events[i], cached.events[i])
		}
	}
	if !reflect.DeepEqual(legacy.levels, cached.levels) {
		t.Fatalf("levels table differs: legacy %d rows, cached %d rows", len(legacy.levels), len(cached.levels))
	}
	if !reflect.DeepEqual(legacy.trend, cached.trend) {
		t.Fatalf("trend_lines table differs: legacy %d rows, cached %d rows", len(legacy.trend), len(cached.trend))
	}
	eqCheckCacheMatchesDB(t, pool, cached)
}
