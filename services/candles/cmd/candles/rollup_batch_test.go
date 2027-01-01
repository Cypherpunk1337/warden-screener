package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"slices"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"warden/services/candles/internal/backfill"
	"warden/services/candles/internal/database"
)

type rollupTestBackfiller struct {
	mu          sync.Mutex
	backfilling map[string]bool
	requested   []string
}

func (b *rollupTestBackfiller) BackfillAll(context.Context, []string) {}
func (b *rollupTestBackfiller) BackfillSymbol(_ context.Context, symbol string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.requested = append(b.requested, symbol)
	return nil
}
func (b *rollupTestBackfiller) BackfillGap(context.Context, string, backfill.Gap) error { return nil }
func (b *rollupTestBackfiller) IsBackfilling(symbol string) bool                        { return b.backfilling[symbol] }

func legacyRollup(ctx context.Context, stores []*intervalStore, target *intervalStore, nc *nats.Conn, natsSubject, symbol string, source database.Candle) {
	sourceStore := findStore(stores, target.rollupFrom)
	if sourceStore == nil {
		return
	}

	bucketStart := source.OpenTime - source.OpenTime%target.intervalMs
	if source.OpenTime+sourceStore.intervalMs != bucketStart+target.intervalMs {
		return
	}

	parts, err := sourceStore.repo.GetRange(ctx, symbol, bucketStart, bucketStart+target.intervalMs)
	if err != nil {
		slog.Error("rollup read source failed", "symbol", symbol, "interval", target.interval, "error", err)
		return
	}

	expected := int(target.intervalMs / sourceStore.intervalMs)
	if len(parts) < expected {
		slog.Warn("rollup source incomplete, falling back to backfill", "symbol", symbol, "interval", target.interval, "have", len(parts), "want", expected)
		go func() {
			if err := target.backfill.BackfillSymbol(context.Background(), symbol); err != nil {
				slog.Error("rollup backfill failed", "symbol", symbol, "interval", target.interval, "error", err)
			}
		}()
		return
	}

	candle := database.Candle{
		Symbol:    symbol,
		OpenTime:  bucketStart,
		CloseTime: bucketStart + target.intervalMs - 1,
		Open:      parts[0].Open,
		High:      parts[0].High,
		Low:       parts[0].Low,
		Close:     parts[len(parts)-1].Close,
	}
	for _, p := range parts {
		if p.High > candle.High {
			candle.High = p.High
		}
		if p.Low < candle.Low {
			candle.Low = p.Low
		}
		candle.VolumeUSDT += p.VolumeUSDT
	}

	if err := target.repo.Upsert(ctx, []database.Candle{candle}); err != nil {
		slog.Error("rollup upsert failed", "symbol", symbol, "interval", target.interval, "error", err)
		return
	}
	if !target.backfill.IsBackfilling(symbol) {
		cutoff := candle.OpenTime - int64(target.windowSize-1)*target.intervalMs
		if err := target.repo.TrimBefore(ctx, symbol, cutoff); err != nil {
			slog.Error("rollup trim failed", "symbol", symbol, "interval", target.interval, "error", err)
		}
	}

	publishCandle(nc, natsSubject, toEvent(target.interval, candle))
}

func TestRollupBatchMatchesLegacyRollup(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	natsURL := os.Getenv("NATS_URL")
	if dsn == "" || natsURL == "" {
		t.Skip("DATABASE_URL and NATS_URL are required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns, cfg.MinConns = 1, 0
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		for _, table := range []string{"candles_rollsrc_x_1h", "candles_rollold_x_4h", "candles_rollnew_x_4h"} {
			if _, err := c.Exec(ctx, "CREATE TEMP TABLE "+table+" (LIKE public.candles_gate_spot_1h INCLUDING ALL)"); err != nil {
				return err
			}
		}
		return nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	nc, err := nats.Connect(natsURL)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	const hour, fourHours = int64(3600000), int64(4 * 3600000)
	bucket := int64(1_800_000_000_000) / fourHours * fourHours
	src := database.NewCandlesRepo(pool, "rollsrc", "x", "1h")
	var sourceRows []database.Candle
	add := func(symbol string, hours ...int64) {
		for _, h := range hours {
			ot := bucket + h*hour
			sourceRows = append(sourceRows, database.Candle{Symbol: symbol, OpenTime: ot, CloseTime: ot + hour - 1, Open: float64(h + 1), High: float64(10 + h), Low: float64(1 - h), Close: float64(h + 2), VolumeUSDT: float64(100 * (h + 1))})
		}
	}
	add("FULL", 0, 1, 2, 3)
	add("PARTIAL", 0, 2, 3)
	add("BUSY", 0, 1, 2, 3)
	add("NOTLAST", 0, 1, 2)
	if err := src.Upsert(ctx, sourceRows); err != nil {
		t.Fatal(err)
	}
	var sources []database.Candle
	for _, c := range sourceRows {
		if c.OpenTime == bucket+3*hour || (c.Symbol == "NOTLAST" && c.OpenTime == bucket+2*hour) {
			sources = append(sources, c)
		}
	}

	type outcome struct {
		rows      map[string][]database.Candle
		events    []string
		requested []string
	}
	run := func(kind string, apply func(stores []*intervalStore, target *intervalStore, subject string)) outcome {
		target := database.NewCandlesRepo(pool, "roll"+kind, "x", "4h")
		var old []database.Candle
		for _, symbol := range []string{"FULL", "PARTIAL", "BUSY"} {
			for i := int64(1); i <= 3; i++ {
				ot := bucket - i*fourHours
				old = append(old, database.Candle{Symbol: symbol, OpenTime: ot, CloseTime: ot + fourHours - 1, Open: 1, High: 1, Low: 1, Close: 1, VolumeUSDT: 1})
			}
		}
		if err := target.Upsert(ctx, old); err != nil {
			t.Fatal(err)
		}
		bf := &rollupTestBackfiller{backfilling: map[string]bool{"BUSY": true}}
		sourceStore := &intervalStore{interval: "1h", intervalMs: hour, windowSize: 300, repo: src, backfill: bf}
		targetStore := &intervalStore{interval: "4h", intervalMs: fourHours, windowSize: 2, rollupFrom: "1h", repo: target, backfill: bf}
		subject := "test.rollup." + kind
		var mu sync.Mutex
		var events []string
		sub, err := nc.Subscribe(subject, func(m *nats.Msg) {
			mu.Lock()
			events = append(events, string(m.Data))
			mu.Unlock()
		})
		if err != nil {
			t.Fatal(err)
		}
		apply([]*intervalStore{sourceStore, targetStore}, targetStore, subject)
		_ = nc.Flush()
		time.Sleep(200 * time.Millisecond)
		_ = sub.Unsubscribe()
		rows := map[string][]database.Candle{}
		for _, symbol := range []string{"FULL", "PARTIAL", "BUSY", "NOTLAST"} {
			r, err := target.GetAllBySymbol(ctx, symbol)
			if err != nil {
				t.Fatal(err)
			}
			rows[symbol] = r
		}
		mu.Lock()
		defer mu.Unlock()
		sort.Strings(events)
		bf.mu.Lock()
		defer bf.mu.Unlock()
		req := slices.Clone(bf.requested)
		sort.Strings(req)
		return outcome{rows: rows, events: slices.Clone(events), requested: req}
	}

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	legacy := run("old", func(stores []*intervalStore, target *intervalStore, subject string) {
		for _, c := range sources {
			legacyRollup(ctx, stores, target, nc, subject, c.Symbol, c)
		}
	})
	time.Sleep(100 * time.Millisecond)
	batched := run("new", func(stores []*intervalStore, target *intervalStore, subject string) {
		rollupBatch(ctx, stores, target, nc, subject, sources)
	})
	time.Sleep(100 * time.Millisecond)

	for symbol, want := range legacy.rows {
		got := batched.rows[symbol]
		if len(got) != len(want) {
			t.Fatalf("%s: got %d rows, want %d\n got=%+v\nwant=%+v", symbol, len(got), len(want), got, want)
		}
		for i := range want {
			if got[i].OpenTime != want[i].OpenTime || got[i].Open != want[i].Open || got[i].High != want[i].High || got[i].Low != want[i].Low || got[i].Close != want[i].Close || got[i].VolumeUSDT != want[i].VolumeUSDT {
				t.Fatalf("%s row %d: got %+v want %+v", symbol, i, got[i], want[i])
			}
		}
	}
	if len(legacy.rows["FULL"]) != 2 || len(legacy.rows["BUSY"]) != 4 {
		t.Fatalf("scenario did not exercise trim: FULL=%d BUSY=%d", len(legacy.rows["FULL"]), len(legacy.rows["BUSY"]))
	}
	if !slices.Equal(legacy.events, batched.events) || len(legacy.events) != 2 {
		t.Fatalf("events differ:\n legacy=%v\n batched=%v", legacy.events, batched.events)
	}
	var ev candleEvent
	if err := json.Unmarshal([]byte(batched.events[0]), &ev); err != nil || ev.Interval != "4h" {
		t.Fatalf("unexpected event %s: %v", batched.events[0], err)
	}
	time.Sleep(100 * time.Millisecond)
	if !slices.Equal(legacy.requested, batched.requested) || !slices.Equal(batched.requested, []string{"PARTIAL"}) {
		t.Fatalf("backfill requests differ: legacy=%v batched=%v", legacy.requested, batched.requested)
	}
}
