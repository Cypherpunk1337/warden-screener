package database

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func densityTestRepo(t *testing.T) *DensityRepo {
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
		_, err := conn.Exec(ctx, `CREATE TEMP TABLE densities (LIKE public.densities INCLUDING ALL)`)
		return err
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return &DensityRepo{pool: pool}
}

func TestApplyBatchUpsertsUpdatesAndDeletes(t *testing.T) {
	r := densityTestRepo(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)
	crossed := now.Add(time.Minute)

	first := DensityRow{Symbol: "AAA", Side: "bid", Price: 0.1234567, VolumeUSDT: 100, State: "confirmed", BaseAsset: "A", BaseSize: 50, Crossed1xAt: now, LastSeenAt: now, MidPrice: 0.13, DistancePercent: 1.5}
	second := DensityRow{Symbol: "BBB", Side: "ask", Price: 42, VolumeUSDT: 200, State: "confirmed", BaseAsset: "B", BaseSize: 60, Crossed1xAt: now, LastSeenAt: now, MidPrice: 41, DistancePercent: 2.5}
	if err := r.ApplyBatch(ctx, "x", "y", []DensityRow{first, second}, nil, nil, nil); err != nil {
		t.Fatal(err)
	}

	updated := first
	updated.VolumeUSDT = 300
	updated.Crossed2xAt = &crossed
	if err := r.ApplyBatch(ctx, "x", "y", []DensityRow{updated}, []string{"BBB"}, []string{"ask"}, []float64{42}); err != nil {
		t.Fatal(err)
	}

	withoutCrossed := first
	withoutCrossed.VolumeUSDT = 400
	withoutCrossed.SizeClass = "large"
	withoutCrossed.AvgLevelUSDT = 0.5
	if err := r.ApplyBatch(ctx, "x", "y", []DensityRow{withoutCrossed}, nil, nil, nil); err != nil {
		t.Fatal(err)
	}

	rows, err := r.GetByExchangeMarket(ctx, "x", "y")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected one row after delete, got %d", len(rows))
	}
	got := rows[0]
	if got.Symbol != "AAA" || got.Price != first.Price || got.VolumeUSDT != 400 {
		t.Fatalf("unexpected row: %+v", got)
	}
	if got.Crossed2xAt == nil || !got.Crossed2xAt.Equal(crossed) {
		t.Fatalf("crossed_2x_at must survive a later update without it: %+v", got.Crossed2xAt)
	}
	if got.SizeClass != "large" || got.AvgLevelUSDT != 0.5 {
		t.Fatalf("size class and average level must round-trip: %q %v", got.SizeClass, got.AvgLevelUSDT)
	}
	if !got.Crossed1xAt.Equal(now) {
		t.Fatalf("crossed_1x_at must keep the first value: %v", got.Crossed1xAt)
	}
}

func TestApplyBatchEmptyIsNoop(t *testing.T) {
	r := densityTestRepo(t)
	if err := r.ApplyBatch(context.Background(), "x", "y", nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
}
