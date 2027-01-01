package backfill

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	gatespot "warden/exchange-clients/gate/spot"
	"warden/services/candles/internal/binance"
	"warden/services/candles/internal/database"
)

type GateSpotBackfill struct {
	client     *binance.ProxyClient
	baseURL    string
	cfg        ProxyFetchConfig
	repo       *database.CandlesRepo
	windowSize int
	interval   string
	intervalMs int64
	running    sync.Map
	slots      chan struct{}
}

func NewGateSpotBackfill(client *binance.ProxyClient, baseURL string, cfg ProxyFetchConfig, repo *database.CandlesRepo, windowSize int, interval string, intervalMs int64) *GateSpotBackfill {
	return &GateSpotBackfill{
		client:     client,
		baseURL:    baseURL,
		cfg:        cfg,
		repo:       repo,
		windowSize: windowSize,
		interval:   interval,
		intervalMs: intervalMs,
		slots:      make(chan struct{}, max(1, cfg.MaxParallel)),
	}
}

func (b *GateSpotBackfill) BackfillAll(ctx context.Context, symbols []string) {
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
		slog.Error("gateSpot backfill state failed, falling back to per symbol", "interval", b.interval, "error", err)
		release()
		runParallel(ctx, symbols, b.cfg.MaxParallel, "gateSpot", b.BackfillSymbol)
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
	runParallel(ctx, claimed, b.cfg.MaxParallel, "gateSpot", func(ctx context.Context, symbol string) error {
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
			slog.Info("gateSpot backfill done", "symbol", symbol, "interval", b.interval, "type", "full")
		case missingCount <= 1 && state.Count >= b.windowSize:
		case missingCount > 0:
			mu.Lock()
			tailSymbols = append(tailSymbols, symbol)
			tailAfters = append(tailAfters, state.LastOpenTime)
			mu.Unlock()
			if err := withSlot(ctx, func() error { return b.fetchAndUpsert(ctx, symbol, missingCount, nil) }); err != nil {
				return err
			}
			slog.Info("gateSpot backfill done", "symbol", symbol, "interval", b.interval, "tail", missingCount)
		}
		return nil
	})

	tails, err := b.repo.TailStates(ctx, tailSymbols, tailAfters)
	if err != nil {
		slog.Error("gateSpot backfill tail state failed", "interval", b.interval, "error", err)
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
		slog.Error("gateSpot backfill state failed", "interval", b.interval, "error", err)
		return
	}
	padded := make(map[string]bool)
	for symbol, state := range padStates {
		if state.Count < b.windowSize {
			padded[symbol] = true
		}
	}
	runParallel(ctx, padCandidates, b.cfg.MaxParallel, "gateSpot", func(ctx context.Context, symbol string) error {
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
		slog.Error("gateSpot backfill state failed", "interval", b.interval, "error", err)
		return
	}
	runParallel(ctx, gapCandidates, b.cfg.MaxParallel, "gateSpot", func(ctx context.Context, symbol string) error {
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
		slog.Error("gateSpot backfill trim failed", "interval", b.interval, "error", err)
	}
}

func (b *GateSpotBackfill) BackfillGap(ctx context.Context, symbol string, gap Gap) error {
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

func (b *GateSpotBackfill) IsBackfilling(symbol string) bool {
	_, ok := b.running.Load(symbol)
	return ok
}

func (b *GateSpotBackfill) BackfillSymbol(ctx context.Context, symbol string) error {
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

	slog.Info("gateSpot backfill done", "symbol", symbol, "interval", b.interval, "tail", missingCount)
	return b.trim(ctx, symbol)
}

func (b *GateSpotBackfill) fullBackfill(ctx context.Context, symbol string) error {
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
	slog.Info("gateSpot backfill done", "symbol", symbol, "interval", b.interval, "type", "full")
	return nil
}

func (b *GateSpotBackfill) FetchGap(ctx context.Context, symbol string, gap Gap) ([]database.Candle, error) {
	count := int((gap.Before-gap.After)/b.intervalMs) - 1
	if count <= 0 {
		return nil, nil
	}
	count = min(count, b.windowSize)
	select {
	case b.slots <- struct{}{}:
		defer func() { <-b.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	end := gap.Before - 1
	return b.fetchCandles(ctx, symbol, count, &end)
}

func (b *GateSpotBackfill) fetchAndUpsert(ctx context.Context, symbol string, count int, end *int64) error {
	candles, fetchErr := b.fetchCandles(ctx, symbol, count, end)
	if len(candles) > 0 {
		if err := b.repo.Upsert(ctx, candles); err != nil {
			return err
		}
	}
	return fetchErr
}

func (b *GateSpotBackfill) fetchCandles(ctx context.Context, symbol string, count int, end *int64) ([]database.Candle, error) {
	nowMs := time.Now().UnixMilli()
	var all []gatespot.Kline
	var fetchErr error

	for count > 0 {
		limit := count
		if limit > 1000 {
			limit = 1000
		}
		klines, err := b.fetchKlines(ctx, symbol, b.interval, limit, end)
		if err != nil {
			all = append(all, klines...)
			fetchErr = err
			break
		}
		if len(klines) == 0 {
			break
		}
		all = append(all, klines...)
		count -= len(klines)

		if len(klines) < limit {
			break
		}

		oldest := oldestGateSpotOpenTime(klines)
		end = &oldest
	}

	if len(all) == 0 {
		return nil, fetchErr
	}

	slices.Reverse(all)

	var candles []database.Candle
	for _, k := range all {
		if k.OpenTime+b.intervalMs > nowMs {
			continue
		}
		candles = append(candles, database.Candle{
			Symbol:     symbol,
			OpenTime:   k.OpenTime,
			CloseTime:  k.OpenTime + b.intervalMs - 1,
			Open:       k.Open,
			High:       k.High,
			Low:        k.Low,
			Close:      k.Close,
			VolumeUSDT: k.QuoteVolume,
		})
	}
	return candles, fetchErr
}

func (b *GateSpotBackfill) padFromBeginning(ctx context.Context, symbol string) error {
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

func (b *GateSpotBackfill) padBefore(ctx context.Context, symbol string, count int, firstOpenTime int64) error {
	return b.fetchAndUpsert(ctx, symbol, b.windowSize-count, &firstOpenTime)
}

func (b *GateSpotBackfill) fillGaps(ctx context.Context, symbol string) error {
	openTimes, err := b.repo.GetOpenTimes(ctx, symbol, b.windowSize)
	if err != nil {
		return err
	}

	gaps := DetectGaps(openTimes, b.intervalMs)
	return b.fillGapList(ctx, symbol, gaps)
}

func (b *GateSpotBackfill) fillGapList(ctx context.Context, symbol string, gaps []Gap) error {
	if len(gaps) == 0 {
		return nil
	}

	slog.Info("gateSpot filling gaps", "symbol", symbol, "interval", b.interval, "gaps", len(gaps))
	for _, gap := range gaps {
		gapCount := int((gap.Before-gap.After)/b.intervalMs) - 1
		end := gap.Before - 1
		if err := b.fetchAndUpsert(ctx, symbol, gapCount, &end); err != nil {
			return err
		}
	}
	return nil
}

func oldestGateSpotOpenTime(klines []gatespot.Kline) int64 {
	oldest := klines[0].OpenTime
	for _, k := range klines[1:] {
		if k.OpenTime < oldest {
			oldest = k.OpenTime
		}
	}
	return oldest
}

func (b *GateSpotBackfill) fetchKlines(ctx context.Context, symbol, interval string, limit int, end *int64) ([]gatespot.Kline, error) {
	q := url.Values{"currency_pair": {symbol}, "interval": {interval}, "limit": {strconv.Itoa(limit)}}
	if end != nil {
		q.Del("limit")
		to := (*end - 1) / 1000
		q.Set("to", strconv.FormatInt(to, 10))
		q.Set("from", strconv.FormatInt((to/(b.intervalMs/1000)-int64(limit-1))*(b.intervalMs/1000), 10))
	}
	var lastErr error
	for attempt := 0; attempt <= b.cfg.MaxRetries; attempt++ {
		res, p, err := b.client.Get(ctx, b.baseURL+"/spot/candlesticks?"+q.Encode())
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = err
			if p != nil {
				p.MarkCooldown(time.Now().Add(b.cfg.SlowCooldown))
			}
			continue
		}
		if res.Status == http.StatusTooManyRequests || res.Status >= 500 {
			p.MarkCooldown(time.Now().Add(b.cfg.RateLimitCooldown))
			lastErr = fmt.Errorf("gate candles status %d", res.Status)
			continue
		}
		if res.Status != http.StatusOK {
			return nil, fmt.Errorf("gate candles status %d", res.Status)
		}
		klines, parseErr := gatespot.ParseKlines(res.Body, interval)
		if parseErr == nil {
			return klines, nil
		}
		var rows []json.RawMessage
		if err := json.Unmarshal(res.Body, &rows); err != nil {
			return nil, parseErr
		}
		for _, row := range rows {
			data := append(append([]byte{'['}, row...), ']')
			valid, err := gatespot.ParseKlines(data, interval)
			if err == nil {
				klines = append(klines, valid...)
			}
		}
		return klines, fmt.Errorf("gate candle response contains invalid rows: valid=%d total=%d: %w", len(klines), len(rows), parseErr)
	}
	return nil, lastErr
}

func (b *GateSpotBackfill) trim(ctx context.Context, symbol string) error {
	lastOpenTime, exists, err := b.repo.GetLastOpenTime(ctx, symbol)
	if err != nil || !exists {
		return err
	}
	return b.repo.TrimBefore(ctx, symbol, lastOpenTime-int64(b.windowSize-1)*b.intervalMs)
}
