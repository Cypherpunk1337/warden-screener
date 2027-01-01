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

	okxspot "warden/exchange-clients/okx/spot"
	"warden/services/candles/internal/binance"
	"warden/services/candles/internal/database"
)

type OkxSpotBackfill struct {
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

func NewOkxSpotBackfill(client *binance.ProxyClient, baseURL string, cfg ProxyFetchConfig, repo *database.CandlesRepo, windowSize int, interval string, intervalMs int64) *OkxSpotBackfill {
	return &OkxSpotBackfill{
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

func okxSpotBar(interval string) string {
	switch interval {
	case "1m":
		return "1m"
	case "3m":
		return "3m"
	case "5m":
		return "5m"
	case "15m":
		return "15m"
	case "30m":
		return "30m"
	case "1h":
		return "1H"
	case "2h":
		return "2H"
	case "4h":
		return "4H"
	case "6h":
		return "6H"
	case "12h":
		return "12H"
	case "1d":
		return "1Dutc"
	}
	return ""
}

func (b *OkxSpotBackfill) BackfillAll(ctx context.Context, symbols []string) {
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
		slog.Error("okx backfill state failed, falling back to per symbol", "interval", b.interval, "error", err)
		release()
		runParallel(ctx, symbols, b.cfg.MaxParallel, "okx", b.BackfillSymbol)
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
	runParallel(ctx, claimed, b.cfg.MaxParallel, "okx", func(ctx context.Context, symbol string) error {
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
			slog.Info("okx backfill done", "symbol", symbol, "interval", b.interval, "type", "full")
		case missingCount <= 1 && state.Count >= b.windowSize:
		case missingCount > 0:
			mu.Lock()
			tailSymbols = append(tailSymbols, symbol)
			tailAfters = append(tailAfters, state.LastOpenTime)
			mu.Unlock()
			if err := withSlot(ctx, func() error { return b.fetchAndUpsert(ctx, symbol, missingCount, nil) }); err != nil {
				return err
			}
			slog.Info("okx backfill done", "symbol", symbol, "interval", b.interval, "tail", missingCount)
		}
		return nil
	})

	tails, err := b.repo.TailStates(ctx, tailSymbols, tailAfters)
	if err != nil {
		slog.Error("okx backfill tail state failed", "interval", b.interval, "error", err)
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
		slog.Error("okx backfill state failed", "interval", b.interval, "error", err)
		return
	}
	padded := make(map[string]bool)
	for symbol, state := range padStates {
		if state.Count < b.windowSize {
			padded[symbol] = true
		}
	}
	runParallel(ctx, padCandidates, b.cfg.MaxParallel, "okx", func(ctx context.Context, symbol string) error {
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
		slog.Error("okx backfill state failed", "interval", b.interval, "error", err)
		return
	}
	runParallel(ctx, gapCandidates, b.cfg.MaxParallel, "okx", func(ctx context.Context, symbol string) error {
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
		slog.Error("okx backfill trim failed", "interval", b.interval, "error", err)
	}
}

func (b *OkxSpotBackfill) BackfillGap(ctx context.Context, symbol string, gap Gap) error {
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

func (b *OkxSpotBackfill) IsBackfilling(symbol string) bool {
	_, ok := b.running.Load(symbol)
	return ok
}

func (b *OkxSpotBackfill) BackfillSymbol(ctx context.Context, symbol string) error {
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

	slog.Info("okx backfill done", "symbol", symbol, "interval", b.interval, "tail", missingCount)
	return b.trim(ctx, symbol)
}

func (b *OkxSpotBackfill) fullBackfill(ctx context.Context, symbol string) error {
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
	slog.Info("okx backfill done", "symbol", symbol, "interval", b.interval, "type", "full")
	return nil
}

func (b *OkxSpotBackfill) fetchAndUpsert(ctx context.Context, symbol string, count int, after *int64) error {
	nowMs := time.Now().UnixMilli()
	var all []okxspot.Kline

	for count > 0 {
		limit := count
		if limit > 100 {
			limit = 100
		}
		klines, err := b.fetchKlines(ctx, symbol, okxSpotBar(b.interval), limit, after)
		if err != nil {
			return err
		}
		if len(klines) == 0 {
			break
		}
		all = append(all, klines...)
		count -= len(klines)

		if len(klines) < limit {
			break
		}

		oldest := oldestOpenTimeOkxSpot(klines)
		after = &oldest
	}

	if len(all) == 0 {
		return nil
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

	if len(candles) == 0 {
		return nil
	}

	return b.repo.Upsert(ctx, candles)
}

func (b *OkxSpotBackfill) padFromBeginning(ctx context.Context, symbol string) error {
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

func (b *OkxSpotBackfill) padBefore(ctx context.Context, symbol string, count int, firstOpenTime int64) error {
	return b.fetchAndUpsert(ctx, symbol, b.windowSize-count, &firstOpenTime)
}

func (b *OkxSpotBackfill) fillGaps(ctx context.Context, symbol string) error {
	openTimes, err := b.repo.GetOpenTimes(ctx, symbol, b.windowSize)
	if err != nil {
		return err
	}

	gaps := DetectGaps(openTimes, b.intervalMs)
	return b.fillGapList(ctx, symbol, gaps)
}

func (b *OkxSpotBackfill) fillGapList(ctx context.Context, symbol string, gaps []Gap) error {
	if len(gaps) == 0 {
		return nil
	}

	slog.Info("okx filling gaps", "symbol", symbol, "interval", b.interval, "gaps", len(gaps))
	for _, gap := range gaps {
		gapCount := int((gap.Before-gap.After)/b.intervalMs) - 1
		end := gap.Before
		if err := b.fetchAndUpsert(ctx, symbol, gapCount, &end); err != nil {
			return err
		}
	}
	return nil
}

func oldestOpenTimeOkxSpot(klines []okxspot.Kline) int64 {
	oldest := klines[0].OpenTime
	for _, k := range klines[1:] {
		if k.OpenTime < oldest {
			oldest = k.OpenTime
		}
	}
	return oldest
}

type okxSpotKlineResponse struct {
	Code string     `json:"code"`
	Msg  string     `json:"msg"`
	Data [][]string `json:"data"`
}

func (b *OkxSpotBackfill) fetchKlines(ctx context.Context, instID, bar string, limit int, after *int64) ([]okxspot.Kline, error) {
	q := url.Values{}
	q.Set("instId", instID)
	q.Set("bar", bar)
	q.Set("limit", strconv.Itoa(limit))
	if after != nil {
		q.Set("after", strconv.FormatInt(*after, 10))
	}
	fullURL := b.baseURL + "/api/v5/market/history-candles?" + q.Encode()

	attempts := b.cfg.MaxRetries + 1
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		res, p, err := b.client.Get(ctx, fullURL)
		if err != nil {
			if ctx.Err() != nil {
				return nil, err
			}
			p.MarkCooldown(time.Now().Add(b.cfg.SlowCooldown))
			lastErr = fmt.Errorf("okx klines request via %s: %w", p.Label(), err)
			continue
		}
		if res.Status == http.StatusTooManyRequests || res.Status >= 500 {
			p.MarkCooldown(time.Now().Add(b.cfg.RateLimitCooldown))
			lastErr = fmt.Errorf("okx klines rate limited/server error: status %d via %s", res.Status, res.Label)
			continue
		}
		if res.Status != http.StatusOK {
			p.MarkCooldown(time.Now().Add(b.cfg.SlowCooldown))
			lastErr = fmt.Errorf("okx klines status %d via %s", res.Status, res.Label)
			continue
		}
		var resp okxSpotKlineResponse
		if err := json.Unmarshal(res.Body, &resp); err != nil {
			lastErr = fmt.Errorf("okx klines decode via %s: %w", res.Label, err)
			continue
		}
		if resp.Code == "50011" {
			p.MarkCooldown(time.Now().Add(b.cfg.RateLimitCooldown))
			lastErr = fmt.Errorf("okx klines rate limited (code 50011) via %s", res.Label)
			continue
		}
		if resp.Code != "0" {
			return nil, fmt.Errorf("okx api error via %s: %s %s", res.Label, resp.Code, resp.Msg)
		}
		klines := make([]okxspot.Kline, 0, len(resp.Data))
		for _, row := range resp.Data {
			k, err := parseOkxSpotKlineRow(row, b.intervalMs)
			if err != nil {
				continue
			}
			klines = append(klines, k)
		}
		return klines, nil
	}
	return nil, lastErr
}

func parseOkxSpotKlineRow(row []string, intervalMs int64) (okxspot.Kline, error) {
	if len(row) < 8 {
		return okxspot.Kline{}, fmt.Errorf("okx kline row too short: %d", len(row))
	}
	openTime, err := strconv.ParseInt(row[0], 10, 64)
	if err != nil {
		return okxspot.Kline{}, err
	}
	open, err := strconv.ParseFloat(row[1], 64)
	if err != nil {
		return okxspot.Kline{}, err
	}
	high, err := strconv.ParseFloat(row[2], 64)
	if err != nil {
		return okxspot.Kline{}, err
	}
	low, err := strconv.ParseFloat(row[3], 64)
	if err != nil {
		return okxspot.Kline{}, err
	}
	cl, err := strconv.ParseFloat(row[4], 64)
	if err != nil {
		return okxspot.Kline{}, err
	}
	volBase, err := strconv.ParseFloat(row[5], 64)
	if err != nil {
		return okxspot.Kline{}, err
	}
	quoteVol, err := strconv.ParseFloat(row[7], 64)
	if err != nil {
		return okxspot.Kline{}, err
	}
	return okxspot.Kline{
		OpenTime:    openTime,
		Open:        open,
		High:        high,
		Low:         low,
		Close:       cl,
		Volume:      volBase,
		QuoteVolume: quoteVol,
		CloseTime:   openTime + intervalMs - 1,
	}, nil
}

func (b *OkxSpotBackfill) trim(ctx context.Context, symbol string) error {
	lastOpenTime, exists, err := b.repo.GetLastOpenTime(ctx, symbol)
	if err != nil || !exists {
		return err
	}
	return b.repo.TrimBefore(ctx, symbol, lastOpenTime-int64(b.windowSize-1)*b.intervalMs)
}
