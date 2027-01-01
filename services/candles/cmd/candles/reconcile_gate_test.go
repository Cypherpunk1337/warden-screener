package main

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"warden/services/candles/internal/backfill"
	"warden/services/candles/internal/database"
)

type gateReconcileBackfiller struct{}

func (b gateReconcileBackfiller) BackfillAll(context.Context, []string) {}
func (b gateReconcileBackfiller) BackfillSymbol(context.Context, string) error {
	panic("unexpected full backfill")
}
func (b gateReconcileBackfiller) IsBackfilling(string) bool { return false }
func (b gateReconcileBackfiller) BackfillGap(context.Context, string, backfill.Gap) error {
	panic("unexpected gap backfill")
}

func TestGateReconcilePublishesOnlyConfirmedMissingCandles(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL is required for PostgreSQL integration checks")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns, cfg.MinConns = 1, 0
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, `CREATE TEMP TABLE candles_reconcile_test_1m (LIKE public.candles_gate_spot_1m INCLUDING ALL)`)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := database.NewCandlesRepo(pool, "reconcile", "test", "1m")
	target := time.Now().UnixMilli()/60000*60000 - 60000
	candle := func(s string, ts int64) database.Candle {
		return database.Candle{Symbol: s, OpenTime: ts, CloseTime: ts + 59999, Open: 1, High: 1, Low: 1, Close: 1}
	}
	if err := repo.Upsert(ctx, []database.Candle{candle("STALE", target-120000), candle("FRESH", target)}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	requested := map[string]bool{}
	fetch := func(ctx context.Context, s string, g backfill.Gap) ([]database.Candle, error) {
		mu.Lock()
		requested[s] = true
		mu.Unlock()
		if s == "EMPTY" {
			return nil, nil
		}
		var rows []database.Candle
		for ts := g.After + 60000; ts < g.Before; ts += 60000 {
			rows = append(rows, candle(s, ts))
		}
		return rows, nil
	}
	store := &intervalStore{interval: "1m", intervalMs: 60000, windowSize: 10, repo: repo, backfill: gateReconcileBackfiller{}}
	events := make(chan database.Candle, 4)
	commits := 0
	commit := func(fetched, confirmed []database.Candle) {
		commits++
		persistCandles(ctx, store, fetched)
		for _, c := range confirmed {
			events <- c
		}
	}
	if err := reconcileGateClosedInterval(ctx, store, []string{"STALE", "FRESH", "NEW", "EMPTY"}, target, 2, fetch, commit); err != nil {
		t.Fatal(err)
	}
	if commits != 1 {
		t.Fatalf("expected one batched commit, got %d", commits)
	}
	close(events)
	if requested["FRESH"] || len(requested) != 3 {
		t.Fatalf("wrong REST targets: %v", requested)
	}
	got := map[string]bool{}
	for c := range events {
		if c.OpenTime != target || c.VolumeUSDT != 0 {
			t.Fatalf("unexpected event: %+v", c)
		}
		got[c.Symbol] = true
	}
	if len(got) != 2 || !got["STALE"] || !got["NEW"] {
		t.Fatalf("published without REST confirmation: %v", got)
	}
	rows, err := repo.GetRange(ctx, "STALE", target-60000, target+60000)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("missing zero-volume tail: %+v", rows)
	}
}
