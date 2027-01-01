package main

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"warden/services/candles/internal/backfill"
	"warden/services/candles/internal/database"
)

type gateGapFetch func(context.Context, string, backfill.Gap) ([]database.Candle, error)

func reconcileGateClosedCandles(ctx context.Context, s *intervalStore, symbols func() []string, ready *atomic.Bool, delay time.Duration, parallel int, fetch gateGapFetch, commit func(fetched, confirmed []database.Candle)) {
	for ctx.Err() == nil {
		now := time.Now().UnixMilli()
		next := ((now-delay.Milliseconds())/s.intervalMs+1)*s.intervalMs + delay.Milliseconds()
		timer := time.NewTimer(time.Until(time.UnixMilli(next)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if !ready.Load() {
			continue
		}
		if err := reconcileGateClosedInterval(ctx, s, symbols(), next-delay.Milliseconds()-s.intervalMs, parallel, fetch, commit); err != nil {
			slog.Error("gate candle reconciliation failed", "interval", s.interval, "error", err)
		}
	}
}

func reconcileGateClosedInterval(ctx context.Context, s *intervalStore, symbols []string, target int64, parallel int, fetch gateGapFetch, commit func(fetched, confirmed []database.Candle)) error {
	last, err := s.repo.GetLastOpenTimes(ctx, symbols)
	if err != nil {
		return err
	}
	sem := make(chan struct{}, max(1, parallel))
	var wg sync.WaitGroup
	var mu sync.Mutex
	var fetched, confirmed []database.Candle
	for _, symbol := range symbols {
		after, exists := last[symbol]
		if exists && after >= target {
			continue
		}
		if !exists {
			after = target - s.intervalMs
		}
		select {
		case <-ctx.Done():
			wg.Wait()
			return ctx.Err()
		case sem <- struct{}{}:
		}
		wg.Add(1)
		go func(symbol string, after int64) {
			defer wg.Done()
			defer func() { <-sem }()
			rows, err := fetch(ctx, symbol, backfill.Gap{After: after, Before: target + s.intervalMs})
			if err != nil {
				slog.Error("gate candle tail fetch failed", "symbol", symbol, "interval", s.interval, "error", err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			fetched = append(fetched, rows...)
			for _, row := range rows {
				if row.OpenTime == target {
					confirmed = append(confirmed, row)
				}
			}
		}(symbol, after)
	}
	wg.Wait()
	if len(fetched) > 0 {
		commit(fetched, confirmed)
	}
	if len(confirmed) > 0 {
		slog.Info("gate closed candles reconciled", "interval", s.interval, "symbols", len(confirmed))
	}
	return nil
}
