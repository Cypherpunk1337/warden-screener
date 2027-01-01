package backfill

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	hlfutures "warden/exchange-clients/hyperliquid/futures"
	"warden/services/candles/internal/database"
)

type HyperliquidFuturesBackfill struct {
	api        *hlfutures.API
	pacer      *pacer
	cfg        ProxyFetchConfig
	repo       *database.CandlesRepo
	windowSize int
	interval   string
	intervalMs int64
	running    sync.Map
	slots      chan struct{}
}

func NewHyperliquidFuturesBackfill(api *hlfutures.API, requestsPerMinute int, cfg ProxyFetchConfig, repo *database.CandlesRepo, windowSize int, interval string, intervalMs int64) *HyperliquidFuturesBackfill {
	return &HyperliquidFuturesBackfill{
		api:        api,
		pacer:      newPacer(time.Minute / time.Duration(max(1, requestsPerMinute))),
		cfg:        cfg,
		repo:       repo,
		windowSize: windowSize,
		interval:   interval,
		intervalMs: intervalMs,
		slots:      make(chan struct{}, max(1, cfg.MaxParallel)),
	}
}

func (b *HyperliquidFuturesBackfill) BackfillAll(ctx context.Context, symbols []string) {
	claimed := make([]string, 0, len(symbols))
	for _, symbol := range symbols {
		if _, loaded := b.running.LoadOrStore(symbol, struct{}{}); !loaded {
			claimed = append(claimed, symbol)
		}
	}
	release := func() {
		for _, symbol := range claimed {
			b.running.Delete(symbol)
		}
	}

	initial, err := b.repo.SymbolStates(ctx, claimed, b.windowSize, b.intervalMs)
	if err != nil {
		slog.Error("hyperliquidFutures backfill state failed, falling back to per symbol", "interval", b.interval, "error", err)
		release()
		runParallel(ctx, symbols, b.cfg.MaxParallel, "hyperliquidFutures", b.BackfillSymbol)
		return
	}
	defer release()

	withSlot := func(ctx context.Context, fn func() error) error {
		select {
		case b.slots <- struct{}{}:
			defer func() { <-b.slots }()
		case <-ctx.Done():
			return ctx.Err()
		}
		return fn()
	}

	var mu sync.Mutex
	full := make(map[string]bool)
	var tailSymbols []string
	var tailAfters []int64
	nowMs := time.Now().UnixMilli()
	runParallel(ctx, claimed, b.cfg.MaxParallel, "hyperliquidFutures", func(ctx context.Context, symbol string) error {
		state, exists := initial[symbol]
		missingCount := int((nowMs - state.LastOpenTime) / b.intervalMs)
		switch {
		case !exists || missingCount >= b.windowSize:
			mu.Lock()
			full[symbol] = true
			mu.Unlock()
			if err := withSlot(ctx, func() error { return b.fetchAndUpsert(ctx, symbol, b.windowSize, nil) }); err != nil {
				return err
			}
			slog.Info("hyperliquidFutures backfill done", "symbol", symbol, "interval", b.interval, "type", "full")
		case missingCount <= 1 && state.Count >= b.windowSize:
		case missingCount > 0:
			mu.Lock()
			tailSymbols = append(tailSymbols, symbol)
			tailAfters = append(tailAfters, state.LastOpenTime)
			mu.Unlock()
			if err := withSlot(ctx, func() error { return b.fetchAndUpsert(ctx, symbol, missingCount, nil) }); err != nil {
				return err
			}
			slog.Info("hyperliquidFutures backfill done", "symbol", symbol, "interval", b.interval, "tail", missingCount)
		}
		return nil
	})

	tails, err := b.repo.TailStates(ctx, tailSymbols, tailAfters)
	if err != nil {
		slog.Error("hyperliquidFutures backfill tail state failed", "interval", b.interval, "error", err)
		return
	}

	var padCandidates []string
	for _, symbol := range claimed {
		if state, exists := initial[symbol]; full[symbol] || !exists || state.Count < b.windowSize {
			padCandidates = append(padCandidates, symbol)
		}
	}
	padStates, err := b.repo.SymbolStates(ctx, padCandidates, b.windowSize, b.intervalMs)
	if err != nil {
		slog.Error("hyperliquidFutures backfill state failed", "interval", b.interval, "error", err)
		return
	}
	padded := make(map[string]bool)
	for symbol, state := range padStates {
		if state.Count < b.windowSize {
			padded[symbol] = true
		}
	}
	runParallel(ctx, padCandidates, b.cfg.MaxParallel, "hyperliquidFutures", func(ctx context.Context, symbol string) error {
		state, ok := padStates[symbol]
		if !ok || !padded[symbol] {
			return nil
		}
		return withSlot(ctx, func() error { return b.padBefore(ctx, symbol, state.Count, state.FirstOpenTime) })
	})

	var gapCandidates []string
	for _, symbol := range claimed {
		state := initial[symbol]
		tail, tailed := tails[symbol]
		brokenTail := tailed && tail.Count > 0 && int64(tail.Count) != (tail.LastOpenTime-state.LastOpenTime)/b.intervalMs
		if full[symbol] || padded[symbol] || len(state.Gaps) > 0 || brokenTail {
			gapCandidates = append(gapCandidates, symbol)
		}
	}
	gapStates, err := b.repo.SymbolStates(ctx, gapCandidates, b.windowSize, b.intervalMs)
	if err != nil {
		slog.Error("hyperliquidFutures backfill state failed", "interval", b.interval, "error", err)
		return
	}
	runParallel(ctx, gapCandidates, b.cfg.MaxParallel, "hyperliquidFutures", func(ctx context.Context, symbol string) error {
		state, ok := gapStates[symbol]
		if !ok || len(state.Gaps) == 0 {
			return nil
		}
		return withSlot(ctx, func() error { return b.fillGapList(ctx, symbol, gapsFromRanges(state.Gaps)) })
	})

	trimSymbols := make([]string, 0, len(claimed))
	trimCutoffs := make([]int64, 0, len(claimed))
	for _, symbol := range claimed {
		var first, last int64
		if state, ok := gapStates[symbol]; ok {
			first, last = state.FirstOpenTime, state.LastOpenTime
		} else if state, ok := padStates[symbol]; ok {
			first, last = state.FirstOpenTime, state.LastOpenTime
		} else if state, ok := initial[symbol]; ok {
			first, last = state.FirstOpenTime, state.LastOpenTime
			if tail := tails[symbol]; tail.Count > 0 {
				last = max(last, tail.LastOpenTime)
			}
		} else {
			continue
		}
		cutoff := last - int64(b.windowSize-1)*b.intervalMs
		if first >= cutoff {
			continue
		}
		trimSymbols = append(trimSymbols, symbol)
		trimCutoffs = append(trimCutoffs, cutoff)
	}
	if err := b.repo.TrimBeforeBatch(ctx, trimSymbols, trimCutoffs); err != nil {
		slog.Error("hyperliquidFutures backfill trim failed", "interval", b.interval, "error", err)
	}
}

func (b *HyperliquidFuturesBackfill) BackfillGap(ctx context.Context, symbol string, gap Gap) error {
	count := int((gap.Before-gap.After)/b.intervalMs) - 1
	if count <= 0 {
		return nil
	}
	count = min(count, b.windowSize)
	select {
	case b.slots <- struct{}{}:
		defer func() { <-b.slots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	end := gap.Before - 1
	if err := b.fetchAndUpsert(ctx, symbol, count, &end); err != nil {
		return err
	}
	return b.trim(ctx, symbol)
}

func (b *HyperliquidFuturesBackfill) IsBackfilling(symbol string) bool {
	_, ok := b.running.Load(symbol)
	return ok
}

func (b *HyperliquidFuturesBackfill) BackfillSymbol(ctx context.Context, symbol string) error {
	if _, loaded := b.running.LoadOrStore(symbol, struct{}{}); loaded {
		slog.Debug("backfill already running, skipping", "symbol", symbol)
		return nil
	}
	defer b.running.Delete(symbol)
	select {
	case b.slots <- struct{}{}:
		defer func() { <-b.slots }()
	case <-ctx.Done():
		return ctx.Err()
	}

	lastOpenTime, exists, err := b.repo.GetLastOpenTime(ctx, symbol)
	if err != nil {
		return err
	}

	if !exists {
		return b.fullBackfill(ctx, symbol)
	}

	nowMs := time.Now().UnixMilli()
	missingCount := int((nowMs - lastOpenTime) / b.intervalMs)

	if missingCount <= 1 {
		count, err := b.repo.CountBySymbol(ctx, symbol)
		if err != nil {
			return err
		}
		if count >= b.windowSize {
			if err := b.fillGaps(ctx, symbol); err != nil {
				return err
			}
			return b.trim(ctx, symbol)
		}
	}

	if missingCount >= b.windowSize {
		return b.fullBackfill(ctx, symbol)
	}

	if missingCount > 0 {
		if err := b.fetchAndUpsert(ctx, symbol, missingCount, nil); err != nil {
			return err
		}
	}

	if err := b.padFromBeginning(ctx, symbol); err != nil {
		return err
	}

	if err := b.fillGaps(ctx, symbol); err != nil {
		return err
	}

	slog.Info("hyperliquidFutures backfill done", "symbol", symbol, "interval", b.interval, "tail", missingCount)
	return b.trim(ctx, symbol)
}

func (b *HyperliquidFuturesBackfill) fullBackfill(ctx context.Context, symbol string) error {
	if err := b.fetchAndUpsert(ctx, symbol, b.windowSize, nil); err != nil {
		return err
	}
	if err := b.padFromBeginning(ctx, symbol); err != nil {
		return err
	}
	if err := b.fillGaps(ctx, symbol); err != nil {
		return err
	}
	if err := b.trim(ctx, symbol); err != nil {
		return err
	}
	slog.Info("hyperliquidFutures backfill done", "symbol", symbol, "interval", b.interval, "type", "full")
	return nil
}

func (b *HyperliquidFuturesBackfill) fetchAndUpsert(ctx context.Context, symbol string, count int, endTime *int64) error {
	nowMs := time.Now().UnixMilli()
	var all []hlfutures.Kline

	endMs := nowMs
	if endTime != nil {
		endMs = *endTime + 1
	}
	for count > 0 {
		limit := min(count, hyperliquidPageSize)
		startMs := endMs - int64(limit)*b.intervalMs
		klines, err := b.fetchKlines(ctx, symbol, b.interval, startMs, endMs)
		if err != nil {
			return err
		}
		all = append(all, klines...)
		count -= limit
		endMs = startMs
		if startMs <= 0 {
			break
		}
	}

	if len(all) == 0 {
		return nil
	}

	var candles []database.Candle
	for _, k := range all {
		if k.OpenTime+b.intervalMs > nowMs {
			continue
		}
		candles = append(candles, database.Candle{
			Symbol:     symbol,
			OpenTime:   k.OpenTime,
			CloseTime:  k.CloseTime,
			Open:       k.Open,
			High:       k.High,
			Low:        k.Low,
			Close:      k.Close,
			VolumeUSDT: k.QuoteVolume,
		})
	}

	if len(candles) == 0 {
		return nil
	}

	return b.repo.Upsert(ctx, candles)
}

func (b *HyperliquidFuturesBackfill) padFromBeginning(ctx context.Context, symbol string) error {
	count, err := b.repo.CountBySymbol(ctx, symbol)
	if err != nil {
		return err
	}
	if count >= b.windowSize {
		return nil
	}

	firstOpenTime, exists, err := b.repo.GetFirstOpenTime(ctx, symbol)
	if err != nil || !exists {
		return err
	}

	return b.padBefore(ctx, symbol, count, firstOpenTime)
}

func (b *HyperliquidFuturesBackfill) padBefore(ctx context.Context, symbol string, count int, firstOpenTime int64) error {
	endTime := firstOpenTime - 1
	return b.fetchAndUpsert(ctx, symbol, b.windowSize-count, &endTime)
}

func (b *HyperliquidFuturesBackfill) fillGaps(ctx context.Context, symbol string) error {
	openTimes, err := b.repo.GetOpenTimes(ctx, symbol, b.windowSize)
	if err != nil {
		return err
	}

	gaps := DetectGaps(openTimes, b.intervalMs)
	return b.fillGapList(ctx, symbol, gaps)
}

func (b *HyperliquidFuturesBackfill) fillGapList(ctx context.Context, symbol string, gaps []Gap) error {
	if len(gaps) == 0 {
		return nil
	}

	slog.Info("hyperliquidFutures filling gaps", "symbol", symbol, "interval", b.interval, "gaps", len(gaps))
	for _, gap := range gaps {
		gapCount := int((gap.Before-gap.After)/b.intervalMs) - 1
		endTime := gap.Before - 1
		if err := b.fetchAndUpsert(ctx, symbol, gapCount, &endTime); err != nil {
			return err
		}
	}
	return nil
}

func (b *HyperliquidFuturesBackfill) fetchKlines(ctx context.Context, symbol, interval string, startMs, endMs int64) ([]hlfutures.Kline, error) {
	var lastErr error
	backoff := time.Second
	for attempt := 0; attempt <= b.cfg.MaxRetries; attempt++ {
		if err := b.pacer.Wait(ctx); err != nil {
			return nil, err
		}
		klines, err := b.api.FetchKlines(ctx, symbol, interval, max(startMs, 0), endMs)
		if err == nil {
			return klines, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		lastErr = fmt.Errorf("hyperliquid futures klines request: %w", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > b.cfg.RateLimitCooldown {
			backoff = b.cfg.RateLimitCooldown
		}
	}
	return nil, lastErr
}

func (b *HyperliquidFuturesBackfill) trim(ctx context.Context, symbol string) error {
	lastOpenTime, exists, err := b.repo.GetLastOpenTime(ctx, symbol)
	if err != nil || !exists {
		return err
	}
	return b.repo.TrimBefore(ctx, symbol, lastOpenTime-int64(b.windowSize-1)*b.intervalMs)
}

func (b *HyperliquidFuturesBackfill) FetchGap(ctx context.Context, symbol string, gap Gap) ([]database.Candle, error) {
	count := int((gap.Before-gap.After)/b.intervalMs) - 1
	if count <= 0 {
		return nil, nil
	}
	select {
	case b.slots <- struct{}{}:
		defer func() { <-b.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	klines, err := b.fetchKlines(ctx, symbol, b.interval, gap.After+b.intervalMs, gap.Before)
	if err != nil {
		return nil, err
	}
	nowMs := time.Now().UnixMilli()
	candles := make([]database.Candle, 0, len(klines))
	for _, k := range klines {
		if k.OpenTime+b.intervalMs > nowMs {
			continue
		}
		candles = append(candles, database.Candle{
			Symbol:     symbol,
			OpenTime:   k.OpenTime,
			CloseTime:  k.CloseTime,
			Open:       k.Open,
			High:       k.High,
			Low:        k.Low,
			Close:      k.Close,
			VolumeUSDT: k.QuoteVolume,
		})
	}
	return candles, nil
}
