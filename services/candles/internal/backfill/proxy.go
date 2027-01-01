package backfill

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

type ProxyFetchConfig struct {
	MaxParallel       int
	MaxRetries        int
	SlowCooldown      time.Duration
	RateLimitCooldown time.Duration
	WeightLimitPerMin int
	WeightSafetyRatio float64
	WeightCooldown    time.Duration
}

func runParallel(ctx context.Context, symbols []string, parallel int, exchange string, fn func(context.Context, string) error) {
	if parallel < 1 {
		parallel = 1
	}
	sem := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	for _, s := range symbols {
		select {
		case <-ctx.Done():
			wg.Wait()
			return
		case sem <- struct{}{}:
		}
		wg.Add(1)
		go func(symbol string) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := fn(ctx, symbol); err != nil {
				slog.Error(exchange+" backfill failed", "symbol", symbol, "error", err)
			}
		}(s)
	}
	wg.Wait()
}
