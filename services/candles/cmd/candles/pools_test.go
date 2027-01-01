package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCandlePoolsRejectInvalidSplit(t *testing.T) {
	for _, writers := range []int{0, -1, 4, 5} {
		writes, backfills, err := connectCandlePools(context.Background(), "postgres://localhost/test?pool_max_conns=4", writers)
		if err == nil || writes != nil || backfills != nil {
			t.Fatalf("accepted invalid worker count %d", writers)
		}
	}
}

func TestCandleWritesDoNotWaitForBackfillConnections(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL is required for PostgreSQL integration checks")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	writes, backfills, err := connectCandlePools(ctx, dsn, int(cfg.MaxConns)/2)
	if err != nil {
		t.Fatal(err)
	}
	defer writes.Close()
	defer backfills.Close()
	if writes.Config().MaxConns+backfills.Config().MaxConns != cfg.MaxConns {
		t.Fatal("total connection budget changed")
	}
	for i := int32(0); i < backfills.Config().MaxConns; i++ {
		conn, err := backfills.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
	}
	if _, err := writes.Exec(ctx, "SELECT 1"); err != nil {
		t.Fatalf("live connection blocked by occupied backfill pool: %v", err)
	}
}
