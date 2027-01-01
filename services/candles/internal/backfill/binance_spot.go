package backfill

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	binancespot "warden/exchange-clients/binance/spot"
	"warden/services/candles/internal/binance"
	"warden/services/candles/internal/database"
)

type BinanceSpotBackfill struct {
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

func NewBinanceSpotBackfill(client *binance.ProxyClient, baseURL string, cfg ProxyFetchConfig, repo *database.CandlesRepo, windowSize int, interval string, intervalMs int64) *BinanceSpotBackfill {
	return &BinanceSpotBackfill{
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

func (b *BinanceSpotBackfill) BackfillAll(ctx context.Context, symbols []string) {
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
		slog.Error("binance backfill state failed, falling back to per symbol", "interval", b.interval, "error", err)
		release()
		runParallel(ctx, symbols, b.cfg.MaxParallel, "binance", b.BackfillSymbol)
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
	runParallel(ctx, claimed, b.cfg.MaxParallel, "binance", func(ctx context.Context, symbol string) error {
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
			slog.Info("binance backfill done", "symbol", symbol, "interval", b.interval, "type", "full")
		case missingCount <= 1 && state.Count >= b.windowSize:
		case missingCount > 0:
			mu.Lock()
			tailSymbols = append(tailSymbols, symbol)
			tailAfters = append(tailAfters, state.LastOpenTime)
			mu.Unlock()
			if err := withSlot(ctx, func() error { return b.fetchAndUpsert(ctx, symbol, missingCount, nil) }); err != nil {
				return err
			}
			slog.Info("binance backfill done", "symbol", symbol, "interval", b.interval, "tail", missingCount)
		}
		return nil
	})

	tails, err := b.repo.TailStates(ctx, tailSymbols, tailAfters)
	if err != nil {
		slog.Error("binance backfill tail state failed", "interval", b.interval, "error", err)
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
		slog.Error("binance backfill state failed", "interval", b.interval, "error", err)
		return
	}
	padded := make(map[string]bool)
	for symbol, state := range padStates {
		if state.Count < b.windowSize {
			padded[symbol] = true
		}
	}
	runParallel(ctx, padCandidates, b.cfg.MaxParallel, "binance", func(ctx context.Context, symbol string) error {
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
		slog.Error("binance backfill state failed", "interval", b.interval, "error", err)
		return
	}
	runParallel(ctx, gapCandidates, b.cfg.MaxParallel, "binance", func(ctx context.Context, symbol string) error {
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
		slog.Error("binance backfill trim failed", "interval", b.interval, "error", err)
	}
}

func (b *BinanceSpotBackfill) BackfillGap(ctx context.Context, symbol string, gap Gap) error {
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

func (b *BinanceSpotBackfill) IsBackfilling(symbol string) bool {
	_, ok := b.running.Load(symbol)
	return ok
}

func (b *BinanceSpotBackfill) BackfillSymbol(ctx context.Context, symbol string) error {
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

	slog.Info("binance backfill done", "symbol", symbol, "interval", b.interval, "tail", missingCount)
	return b.trim(ctx, symbol)
}

func (b *BinanceSpotBackfill) fullBackfill(ctx context.Context, symbol string) error {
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
	slog.Info("binance backfill done", "symbol", symbol, "interval", b.interval, "type", "full")
	return nil
}

func (b *BinanceSpotBackfill) fetchAndUpsert(ctx context.Context, symbol string, count int, endTime *int64) error {
	nowMs := time.Now().UnixMilli()
	var all []binancespot.Kline

	for count > 0 {
		limit := count
		if limit > 1000 {
			limit = 1000
		}
		klines, err := b.fetchKlines(ctx, symbol, b.interval, limit, endTime)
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

		oldest := klines[0].OpenTime - 1
		endTime = &oldest
	}

	if len(all) == 0 {
		return nil
	}

	var candles []database.Candle
	for _, k := range all {
		if k.OpenTime+b.intervalMs > nowMs {
			continue
		}
		tradeCount := k.TradeCount
		takerBuy := k.TakerBuyQuoteVolume
		candles = append(candles, database.Candle{
			Symbol:             symbol,
			OpenTime:           k.OpenTime,
			CloseTime:          k.CloseTime,
			Open:               k.Open,
			High:               k.High,
			Low:                k.Low,
			Close:              k.Close,
			VolumeUSDT:         k.QuoteVolume,
			TradeCount:         &tradeCount,
			TakerBuyVolumeUSDT: &takerBuy,
		})
	}

	if len(candles) == 0 {
		return nil
	}

	return b.repo.Upsert(ctx, candles)
}

func (b *BinanceSpotBackfill) padFromBeginning(ctx context.Context, symbol string) error {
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

func (b *BinanceSpotBackfill) padBefore(ctx context.Context, symbol string, count int, firstOpenTime int64) error {
	endTime := firstOpenTime - 1
	return b.fetchAndUpsert(ctx, symbol, b.windowSize-count, &endTime)
}

func (b *BinanceSpotBackfill) fillGaps(ctx context.Context, symbol string) error {
	openTimes, err := b.repo.GetOpenTimes(ctx, symbol, b.windowSize)
	if err != nil {
		return err
	}

	gaps := DetectGaps(openTimes, b.intervalMs)
	return b.fillGapList(ctx, symbol, gaps)
}

func (b *BinanceSpotBackfill) fillGapList(ctx context.Context, symbol string, gaps []Gap) error {
	if len(gaps) == 0 {
		return nil
	}

	slog.Info("binance filling gaps", "symbol", symbol, "interval", b.interval, "gaps", len(gaps))
	for _, gap := range gaps {
		gapCount := int((gap.Before-gap.After)/b.intervalMs) - 1
		endTime := gap.Before - 1
		if err := b.fetchAndUpsert(ctx, symbol, gapCount, &endTime); err != nil {
			return err
		}
	}
	return nil
}

var binanceSpotBannedUntilRe = regexp.MustCompile(`banned until (\d+)`)

func (b *BinanceSpotBackfill) fetchKlines(ctx context.Context, symbol, interval string, limit int, endTime *int64) ([]binancespot.Kline, error) {
	q := url.Values{}
	q.Set("symbol", symbol)
	q.Set("interval", interval)
	q.Set("limit", strconv.Itoa(limit))
	if endTime != nil {
		q.Set("endTime", strconv.FormatInt(*endTime, 10))
	}
	fullURL := b.baseURL + "/api/v3/klines?" + q.Encode()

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
			lastErr = fmt.Errorf("binance klines request via %s: %w", p.Label(), err)
			continue
		}
		switch {
		case res.Status == http.StatusOK:
			b.applyWeightThrottle(p, res.Headers)
			klines, err := parseBinanceSpotKlines(res.Body)
			if err != nil {
				lastErr = fmt.Errorf("binance klines decode via %s: %w", res.Label, err)
				continue
			}
			return klines, nil
		case res.Status == 418 || res.Status == 429:
			p.MarkCooldown(binanceSpotCooldownUntil(res.Headers, res.Body, b.cfg.RateLimitCooldown))
			lastErr = fmt.Errorf("binance klines rate limited: status %d via %s", res.Status, res.Label)
			continue
		default:
			p.MarkCooldown(time.Now().Add(b.cfg.SlowCooldown))
			lastErr = fmt.Errorf("binance klines status %d via %s", res.Status, res.Label)
			continue
		}
	}
	return nil, lastErr
}

func (b *BinanceSpotBackfill) applyWeightThrottle(p *binance.ProxyEntry, headers http.Header) {
	if b.cfg.WeightLimitPerMin <= 0 || b.cfg.WeightSafetyRatio <= 0 {
		return
	}
	raw := headers.Get("X-Mbx-Used-Weight-1m")
	if raw == "" {
		raw = headers.Get("X-Mbx-Used-Weight")
	}
	if raw == "" {
		return
	}
	used, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return
	}
	threshold := int(float64(b.cfg.WeightLimitPerMin) * b.cfg.WeightSafetyRatio)
	if used < threshold {
		return
	}
	p.MarkCooldown(time.Now().Truncate(time.Minute).Add(time.Minute + b.cfg.WeightCooldown))
}

func binanceSpotCooldownUntil(headers http.Header, body []byte, fallback time.Duration) time.Time {
	now := time.Now()
	var msg struct {
		Msg string `json:"msg"`
	}
	if json.Unmarshal(body, &msg) == nil && msg.Msg != "" {
		if m := binanceSpotBannedUntilRe.FindStringSubmatch(msg.Msg); len(m) == 2 {
			if ts, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				if until := time.UnixMilli(ts); until.After(now) {
					return until
				}
			}
		}
	}
	if v := headers.Get("Retry-After"); v != "" {
		if sec, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && sec > 0 {
			return now.Add(time.Duration(sec) * time.Second)
		}
	}
	return now.Add(fallback)
}

func parseBinanceSpotKlines(body []byte) ([]binancespot.Kline, error) {
	var rows [][]json.RawMessage
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, err
	}
	klines := make([]binancespot.Kline, 0, len(rows))
	for _, row := range rows {
		if len(row) < 8 {
			continue
		}
		k, err := parseBinanceSpotKlineRow(row)
		if err != nil {
			continue
		}
		klines = append(klines, k)
	}
	return klines, nil
}

func parseBinanceSpotKlineRow(row []json.RawMessage) (binancespot.Kline, error) {
	var openTime, closeTime int64
	if err := json.Unmarshal(row[0], &openTime); err != nil {
		return binancespot.Kline{}, err
	}
	if err := json.Unmarshal(row[6], &closeTime); err != nil {
		return binancespot.Kline{}, err
	}
	parseFloat := func(raw json.RawMessage) (float64, error) {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return 0, err
		}
		return strconv.ParseFloat(s, 64)
	}
	open, err := parseFloat(row[1])
	if err != nil {
		return binancespot.Kline{}, err
	}
	high, err := parseFloat(row[2])
	if err != nil {
		return binancespot.Kline{}, err
	}
	low, err := parseFloat(row[3])
	if err != nil {
		return binancespot.Kline{}, err
	}
	cl, err := parseFloat(row[4])
	if err != nil {
		return binancespot.Kline{}, err
	}
	vol, err := parseFloat(row[5])
	if err != nil {
		return binancespot.Kline{}, err
	}
	quoteVol, err := parseFloat(row[7])
	if err != nil {
		return binancespot.Kline{}, err
	}
	return binancespot.Kline{
		OpenTime:    openTime,
		Open:        open,
		High:        high,
		Low:         low,
		Close:       cl,
		Volume:      vol,
		QuoteVolume: quoteVol,
		CloseTime:   closeTime,
	}, nil
}

func (b *BinanceSpotBackfill) trim(ctx context.Context, symbol string) error {
	lastOpenTime, exists, err := b.repo.GetLastOpenTime(ctx, symbol)
	if err != nil || !exists {
		return err
	}
	return b.repo.TrimBefore(ctx, symbol, lastOpenTime-int64(b.windowSize-1)*b.intervalMs)
}
