package backfill

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"warden/services/candles/internal/binance"
	"warden/services/candles/internal/database"
)

func TestGateGapBackfillAfterLiveCandleWritten(t *testing.T) {
	for _, mode := range []string{"live_gap", "startup"} {
		t.Run(mode, func(t *testing.T) {
			dsn := os.Getenv("DATABASE_URL")
			if dsn == "" {
				t.Skip("DATABASE_URL is required for PostgreSQL integration checks")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			cfg, err := pgxpool.ParseConfig(dsn)
			if err != nil {
				t.Fatal(err)
			}
			cfg.MaxConns, cfg.MinConns = 1, 0
			cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
				_, err := conn.Exec(ctx, `CREATE TEMP TABLE candles_gate_spot_1m (LIKE public.candles_gate_spot_1m INCLUDING ALL)`)
				return err
			}
			pool, err := pgxpool.NewWithConfig(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			repo := database.NewCandlesRepo(pool, "gate", "spot", "1m")
			base := time.Now().UnixMilli()/60000*60000 - 240000
			var seed []database.Candle
			for _, offset := range []int64{-120000, -60000, 0, 180000} {
				seed = append(seed, database.Candle{Symbol: "TEST_USDT", OpenTime: base + offset, CloseTime: base + offset + 59999, Open: 7, High: 7, Low: 7, Close: 7})
			}
			if err := repo.Upsert(ctx, seed); err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				q := r.URL.Query()
				if q.Get("from") != strconv.FormatInt((base+60000)/1000, 10) || q.Get("to") != strconv.FormatInt((base+180000)/1000-1, 10) || q.Has("limit") {
					t.Errorf("requested wrong gap bounds: %v", q)
				}
				rows := [][]string{}
				for _, offset := range []int64{60000, 120000} {
					rows = append(rows, []string{strconv.FormatInt((base+offset)/1000, 10), "0", "7", "7", "7", "7", "0", "true"})
				}
				json.NewEncoder(w).Encode(rows)
			}))
			defer server.Close()
			client, err := binance.NewProxyClient(time.Second, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			b := NewGateSpotBackfill(client, server.URL, ProxyFetchConfig{MaxParallel: 1}, repo, 4, "1m", 60000)
			b.slots <- struct{}{}
			done := make(chan error, 1)
			go func() {
				if mode == "startup" {
					done <- b.BackfillSymbol(ctx, "TEST_USDT")
				} else {
					done <- b.BackfillGap(ctx, "TEST_USDT", Gap{After: base, Before: base + 180000})
				}
			}()
			select {
			case err := <-done:
				t.Fatalf("bypassed occupied backfill slot: %v", err)
			case <-time.After(20 * time.Millisecond):
			}
			if calls.Load() != 0 {
				t.Fatal("HTTP request bypassed backfill limit")
			}
			<-b.slots
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			rows, err := repo.GetRange(ctx, "TEST_USDT", base, base+240000)
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 4 || rows[1].OpenTime != base+60000 || rows[2].OpenTime != base+120000 || rows[1].VolumeUSDT != 0 || rows[2].VolumeUSDT != 0 {
				t.Fatalf("gap not restored after newer live candle: %+v", rows)
			}
			if calls.Load() != 1 {
				t.Fatalf("expected one range request, got %d", calls.Load())
			}
			if err := b.BackfillGap(ctx, "TEST_USDT", Gap{After: base, Before: base + 60000}); err != nil {
				t.Fatal(err)
			}
			if calls.Load() != 1 {
				t.Fatal("requested an empty gap")
			}

		})
	}
}

func TestGateBackfillPreservesValidRowsFromInvalidResponse(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL is required for PostgreSQL integration checks")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns, cfg.MinConns = 1, 0
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `CREATE TEMP TABLE candles_gate_spot_1d (LIKE public.candles_gate_spot_1d INCLUDING ALL)`)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := database.NewCandlesRepo(pool, "gate", "spot", "1d")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([][]string{
			{"1779321600", "0", "170", "170", "170", "170", "0", "true"},
			{"1779408000", "7007104.80108000", "176.52", "189.9", "170.01", "165.538", "35402.89", "true"},
			{"1779494400", "170", "170", "170", "170", "170", "1", "true"},
		})
	}))
	defer server.Close()
	client, err := binance.NewProxyClient(time.Second, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	b := NewGateSpotBackfill(client, server.URL, ProxyFetchConfig{MaxParallel: 1}, repo, 300, "1d", 86400000)
	if err := b.BackfillSymbol(ctx, "SPCX_USDT"); err == nil {
		t.Fatal("invalid exchange response was reported as successful")
	}
	rows, err := repo.GetRange(ctx, "SPCX_USDT", 1779321600000, 1779580800000)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].OpenTime != 1779321600000 || rows[1].OpenTime != 1779494400000 || rows[0].VolumeUSDT != 0 {
		t.Fatalf("valid history lost or invalid candle stored: %+v", rows)
	}
}
