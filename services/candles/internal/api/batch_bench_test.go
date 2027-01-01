package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const benchMinuteMs = int64(60000)

func benchCandlesServer(tb testing.TB, symbols []string, window int) (*httptest.Server, *pgxpool.Pool) {
	tb.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		tb.Skip("DATABASE_URL is required for PostgreSQL integration checks")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		tb.Fatal(err)
	}
	cfg.MaxConns, cfg.MinConns = 1, 0
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `CREATE TEMP TABLE candles_apibench_x_1m (LIKE public.candles_gate_spot_1m INCLUDING ALL)`)
		return err
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(pool.Close)
	last := int64(1_800_000_000_000) / benchMinuteMs * benchMinuteMs
	rows := make([][]any, 0, len(symbols)*window)
	for n, s := range symbols {
		for i := window - 1; i >= 0; i-- {
			ot := last - int64(i)*benchMinuteMs
			var tc, tb any
			if n%2 == 0 {
				tc, tb = int64(i), float64(i)/3
			}
			rows = append(rows, []any{s, ot, ot + benchMinuteMs - 1, 1.0 + float64(i)/7, 2.0 + float64(i)/7, 0.5, 1.5, float64(i) * 11.3, tc, tb})
		}
	}
	if _, err := pool.CopyFrom(context.Background(), pgx.Identifier{"candles_apibench_x_1m"},
		[]string{"symbol", "open_time", "close_time", "open", "high", "low", "close", "volume_usdt", "trade_count", "taker_buy_volume_usdt"},
		pgx.CopyFromRows(rows)); err != nil {
		tb.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), "ANALYZE candles_apibench_x_1m"); err != nil {
		tb.Fatal(err)
	}
	apiMux := http.NewServeMux()
	NewHandler(pool).Register(apiMux)
	root := http.NewServeMux()
	root.Handle("/", GzipMiddleware(apiMux))
	srv := httptest.NewServer(root)
	tb.Cleanup(srv.Close)
	return srv, pool
}

func cpuSeconds() float64 {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	return float64(ru.Utime.Sec+ru.Stime.Sec) + float64(ru.Utime.Usec+ru.Stime.Usec)/1e6
}

func fetchPerSymbol(client *http.Client, base string, symbols []string, limit int) (map[string][]candleResponse, error) {
	out := make(map[string][]candleResponse, len(symbols))
	for _, s := range symbols {
		resp, err := client.Get(fmt.Sprintf("%s/api/v1/candles/apibench/x/%s?interval=1m&limit=%d", base, s, limit))
		if err != nil {
			return nil, err
		}
		var candles []candleResponse
		err = json.NewDecoder(resp.Body).Decode(&candles)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		out[s] = candles
	}
	return out, nil
}

func fetchBatchColumns(client *http.Client, base string, symbols []string, limit, chunk int) (map[string][]candleResponse, error) {
	out := make(map[string][]candleResponse, len(symbols))
	for i := 0; i < len(symbols); i += chunk {
		end := min(i+chunk, len(symbols))
		body, _ := json.Marshal(candlesBatchRequest{Interval: "1m", Limit: limit, Symbols: symbols[i:end]})
		resp, err := client.Post(base+"/api/v1/candles/apibench/x/batch/columns", "application/json", bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		var part map[string]candleColumnsResponse
		err = json.NewDecoder(resp.Body).Decode(&part)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		for s, cols := range part {
			candles := make([]candleResponse, len(cols.OpenTime))
			for j := range candles {
				candles[j] = candleResponse{Symbol: s, OpenTime: cols.OpenTime[j], CloseTime: cols.CloseTime[j], Open: cols.Open[j], High: cols.High[j], Low: cols.Low[j], Close: cols.Close[j], VolumeUSDT: cols.VolumeUSDT[j], TradeCount: cols.TradeCount[j], TakerBuyVolumeUSDT: cols.TakerBuyVolumeUSDT[j]}
			}
			out[s] = candles
		}
	}
	return out, nil
}

func fetchBatchPrices(client *http.Client, base string, symbols []string, limit, chunk int) (int, error) {
	total := 0
	for i := 0; i < len(symbols); i += chunk {
		end := min(i+chunk, len(symbols))
		body, _ := json.Marshal(candlesBatchRequest{Interval: "1m", Limit: limit, Symbols: symbols[i:end]})
		resp, err := client.Post(base+"/api/v1/candles/apibench/x/batch", "application/json", bytes.NewReader(body))
		if err != nil {
			return 0, err
		}
		var part map[string][]priceCandleResponse
		err = json.NewDecoder(resp.Body).Decode(&part)
		resp.Body.Close()
		if err != nil {
			return 0, err
		}
		total += len(part)
	}
	return total, nil
}

func BenchmarkLevelsColdStartFetch(b *testing.B) {
	const symbolsCount, window = 2082, 1000
	symbols := benchSymbolNames(symbolsCount)
	srv, _ := benchCandlesServer(b, symbols, window)
	gzipClient := &http.Client{Timeout: 5 * time.Minute}
	plainClient := &http.Client{Timeout: 5 * time.Minute, Transport: &http.Transport{DisableCompression: true}}
	cases := []struct {
		name string
		run  func() (int, error)
	}{
		{"batch50_prices_gzip", func() (int, error) { return fetchBatchPrices(gzipClient, srv.URL, symbols, window, 50) }},
		{"batch50_prices_plain", func() (int, error) { return fetchBatchPrices(plainClient, srv.URL, symbols, window, 50) }},
		{"batch50_columns_plain", func() (int, error) {
			got, err := fetchBatchColumns(plainClient, srv.URL, symbols, window, 50)
			return len(got), err
		}},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			var cpu float64
			for b.Loop() {
				start := cpuSeconds()
				got, err := c.run()
				cpu += cpuSeconds() - start
				if err != nil {
					b.Fatal(err)
				}
				if got != symbolsCount {
					b.Fatalf("got %d symbols", got)
				}
			}
			b.ReportMetric(cpu/float64(b.N), "cpu-s/op")
		})
	}
}

func benchSymbolNames(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("SYM%04d_USDT", i)
	}
	return out
}

func TestBatchColumnsMatchesPerSymbol(t *testing.T) {
	symbols := benchSymbolNames(30)
	srv, _ := benchCandlesServer(t, symbols[:25], 50)
	client := &http.Client{Timeout: 30 * time.Second}
	for _, limit := range []int{1, 20, 50, 100} {
		want, err := fetchPerSymbol(client, srv.URL, symbols, limit)
		if err != nil {
			t.Fatal(err)
		}
		got, err := fetchBatchColumns(client, srv.URL, symbols, limit, 7)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range symbols {
			if len(want[s]) == 0 && len(got[s]) == 0 {
				continue
			}
			if !reflect.DeepEqual(want[s], got[s]) {
				t.Fatalf("limit=%d symbol=%s: batch differs (%d vs %d rows)", limit, s, len(got[s]), len(want[s]))
			}
		}
	}
}

func BenchmarkMetricsColdStartFetch(b *testing.B) {
	const symbolsCount, window = 2082, 1440
	symbols := benchSymbolNames(symbolsCount)
	srv, _ := benchCandlesServer(b, symbols, window)
	gzipClient := &http.Client{Timeout: 5 * time.Minute}
	plainClient := &http.Client{Timeout: 5 * time.Minute, Transport: &http.Transport{DisableCompression: true}}

	cases := []struct {
		name string
		run  func() (map[string][]candleResponse, error)
	}{
		{"per_symbol_gzip", func() (map[string][]candleResponse, error) {
			return fetchPerSymbol(gzipClient, srv.URL, symbols, window)
		}},
		{"per_symbol_plain", func() (map[string][]candleResponse, error) {
			return fetchPerSymbol(plainClient, srv.URL, symbols, window)
		}},
		{"batch50_columns_plain", func() (map[string][]candleResponse, error) {
			return fetchBatchColumns(plainClient, srv.URL, symbols, window, 50)
		}},
		{"batch200_columns_plain", func() (map[string][]candleResponse, error) {
			return fetchBatchColumns(plainClient, srv.URL, symbols, window, 200)
		}},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			var cpu float64
			for b.Loop() {
				start := cpuSeconds()
				got, err := c.run()
				cpu += cpuSeconds() - start
				if err != nil {
					b.Fatal(err)
				}
				if len(got) != symbolsCount {
					b.Fatalf("got %d symbols", len(got))
				}
			}
			b.ReportMetric(cpu/float64(b.N), "cpu-s/op")
		})
	}
}
