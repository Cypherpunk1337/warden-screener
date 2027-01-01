package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"warden/services/metrics/internal/config"
)

func fakeCandlesAPI(t *testing.T, data map[string][]candleResponse, batchEnabled bool) (*httptest.Server, *atomic.Int64, *atomic.Int64) {
	t.Helper()
	var single, batch atomic.Int64
	last := func(symbol string, limit int) []candleResponse {
		c := data[symbol]
		if len(c) > limit {
			c = c[len(c)-limit:]
		}
		return c
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/candles/{exchange}/{market_type}/{symbol}", func(w http.ResponseWriter, r *http.Request) {
		single.Add(1)
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		out := last(r.PathValue("symbol"), limit)
		if out == nil {
			out = []candleResponse{}
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("POST /api/v1/candles/{exchange}/{market_type}/batch/columns", func(w http.ResponseWriter, r *http.Request) {
		if !batchEnabled {
			http.NotFound(w, r)
			return
		}
		batch.Add(1)
		if r.Header.Get("Accept-Encoding") != "" && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			t.Errorf("cold start client must not request gzip")
		}
		var req candlesBatchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		out := map[string]candleColumns{}
		for _, s := range req.Symbols {
			c := last(s, req.Limit)
			if len(c) == 0 {
				continue
			}
			var cols candleColumns
			for _, k := range c {
				cols.OpenTime = append(cols.OpenTime, k.OpenTime)
				cols.CloseTime = append(cols.CloseTime, k.CloseTime)
				cols.Open = append(cols.Open, k.Open)
				cols.High = append(cols.High, k.High)
				cols.Low = append(cols.Low, k.Low)
				cols.Close = append(cols.Close, k.Close)
				cols.VolumeUSDT = append(cols.VolumeUSDT, k.VolumeUSDT)
				cols.TradeCount = append(cols.TradeCount, k.TradeCount)
				cols.TakerBuyVolumeUSDT = append(cols.TakerBuyVolumeUSDT, k.TakerBuyVolumeUSDT)
			}
			out[s] = cols
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &single, &batch
}

func TestColdStartBatchMatchesPerSymbolFetch(t *testing.T) {
	data := map[string][]candleResponse{}
	symbols := []string{"AAA", "BBB", "CCC", "EMPTY", "DDD", "EEE", "FFF"}
	for n, s := range symbols {
		if s == "EMPTY" {
			continue
		}
		for i := 0; i < 40+n; i++ {
			ot := int64(1_800_000_000_000 + i*60000)
			c := candleResponse{Symbol: s, OpenTime: ot, CloseTime: ot + 59999, Open: float64(i), High: float64(i + 2), Low: float64(i - 1), Close: float64(i + 1), VolumeUSDT: float64(i * 3)}
			if n%2 == 0 {
				tc, tb := int64(i), float64(i)/2
				c.TradeCount, c.TakerBuyVolumeUSDT = &tc, &tb
			}
			data[s] = append(data[s], c)
		}
	}
	for _, batchEnabled := range []bool{true, false} {
		srv, single, batch := fakeCandlesAPI(t, data, batchEnabled)
		cfg := config.Config{CandlesAPIURL: srv.URL, Exchange: "ex", MarketType: "mk", ColdStartBatchSymbols: 3}
		ctx := context.Background()

		want := map[string][]candleResponse{}
		for _, s := range symbols {
			want[s] = fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, s, 30)
		}
		single.Store(0)

		var order []string
		got := map[string][]candleResponse{}
		forEachColdStartCandles(ctx, cfg, symbols, 30, func(s string, candles []candleResponse) {
			order = append(order, s)
			got[s] = candles
		})
		if !reflect.DeepEqual(order, symbols) {
			t.Fatalf("batch=%v: symbols visited out of order: %v", batchEnabled, order)
		}
		for _, s := range symbols {
			if len(want[s]) == 0 && len(got[s]) == 0 {
				continue
			}
			if !reflect.DeepEqual(want[s], got[s]) {
				t.Fatalf("batch=%v symbol=%s: candles differ", batchEnabled, s)
			}
		}
		if batchEnabled && (batch.Load() != 3 || single.Load() != 0) {
			t.Fatalf("expected 3 batch requests and no single ones, got batch=%d single=%d", batch.Load(), single.Load())
		}
		if !batchEnabled && single.Load() != int64(len(symbols)) {
			t.Fatalf("fallback must fetch per symbol, got %d", single.Load())
		}
	}
}
