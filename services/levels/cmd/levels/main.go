package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"slices"

	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"warden/services/levels/internal/config"
	"warden/services/levels/internal/database"
	"warden/services/levels/internal/detector"
	"warden/services/levels/internal/symbols"
)

type candleEvent struct {
	Symbol     string  `json:"symbol"`
	Interval   string  `json:"interval"`
	OpenTime   int64   `json:"open_time"`
	CloseTime  int64   `json:"close_time"`
	Open       float64 `json:"open"`
	High       float64 `json:"high"`
	Low        float64 `json:"low"`
	Close      float64 `json:"close"`
	VolumeUSDT float64 `json:"volume_usdt"`
}

type levelConfirmedEvent struct {
	Symbol         string  `json:"symbol"`
	Exchange       string  `json:"exchange"`
	MarketType     string  `json:"market_type"`
	Timeframe      string  `json:"timeframe"`
	TolerancePct   float64 `json:"tolerance_pct"`
	Side           string  `json:"side"`
	Price          float64 `json:"price"`
	LevelTimestamp int64   `json:"level_timestamp"`
	TouchCount     int     `json:"touch_count"`
}

type levelRemovedEvent struct {
	Symbol     string  `json:"symbol"`
	Exchange   string  `json:"exchange"`
	MarketType string  `json:"market_type"`
	Timeframe  string  `json:"timeframe"`
	Side       string  `json:"side"`
	Price      float64 `json:"price"`
}

type levelTouchEvent struct {
	Symbol           string  `json:"symbol"`
	Exchange         string  `json:"exchange"`
	MarketType       string  `json:"market_type"`
	Timeframe        string  `json:"timeframe"`
	Side             string  `json:"side"`
	LevelPrice       float64 `json:"level_price"`
	DeviationPercent float64 `json:"deviation_percent"`
	CandleOpenTime   int64   `json:"candle_open_time"`
	TouchCount       int     `json:"touch_count"`
}

type levelBrokenEvent struct {
	Symbol            string  `json:"symbol"`
	Exchange          string  `json:"exchange"`
	MarketType        string  `json:"market_type"`
	Timeframe         string  `json:"timeframe"`
	Side              string  `json:"side"`
	Price             float64 `json:"price"`
	BreakoutTimestamp int64   `json:"breakout_timestamp"`
}

type trendPointEvent struct {
	Time  string  `json:"time"`
	Price float64 `json:"price"`
}

type trendLineEvent struct {
	ID         int64             `json:"id"`
	Exchange   string            `json:"exchange"`
	MarketType string            `json:"market_type"`
	Symbol     string            `json:"symbol"`
	Timeframe  string            `json:"timeframe"`
	Side       string            `json:"side"`
	Slope      float64           `json:"slope"`
	Start      trendPointEvent   `json:"start"`
	End        trendPointEvent   `json:"end"`
	TouchCount int               `json:"touch_count"`
	Touches    []trendPointEvent `json:"touches"`
}

type trendSnapshotEvent struct {
	Symbol     string           `json:"symbol"`
	Exchange   string           `json:"exchange"`
	MarketType string           `json:"market_type"`
	Timeframe  string           `json:"timeframe"`
	Lines      []trendLineEvent `json:"lines"`
}

const trendTimeLayout = "2006-01-02T15:04:05Z"

type candleResponse struct {
	Symbol     string  `json:"symbol"`
	OpenTime   int64   `json:"open_time"`
	CloseTime  int64   `json:"close_time"`
	Open       float64 `json:"open"`
	High       float64 `json:"high"`
	Low        float64 `json:"low"`
	Close      float64 `json:"close"`
	VolumeUSDT float64 `json:"volume_usdt"`
}

type eventSubjects struct {
	confirmed string
	touch     string
	broken    string
	removed   string
	trend     string
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	cfg, err := config.FromEnv()
	if err != nil {
		slog.Error("config load failed", "error", err)
		os.Exit(1)
	}
	if cfg.PriceFlushSeconds <= 0 {
		slog.Error("PRICE_FLUSH_SECONDS must be positive")
		os.Exit(1)
	}
	if cfg.ColdStartBatchSymbols < 1 {
		slog.Error("COLD_START_BATCH_SYMBOLS must be positive")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database connect failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	nc, err := nats.Connect(cfg.NatsURL)
	if err != nil {
		slog.Error("nats connect failed", "error", err)
		os.Exit(1)
	}
	defer nc.Close()

	repo := database.NewLevelsRepo(pool)

	var ready atomic.Bool
	if cfg.PprofAddr != "" {
		pprofMux := http.NewServeMux()
		pprofMux.HandleFunc("GET /debug/pprof/", pprof.Index)
		pprofMux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
		go func() {
			if err := http.ListenAndServe(cfg.PprofAddr, pprofMux); err != nil && err != http.ErrServerClosed {
				slog.Error("pprof server error", "error", err)
			}
		}()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		if ready.Load() {
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))

	server := &http.Server{
		Addr:         ":8080",
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 5 * time.Second,
	}
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server error", "error", err)
		}
	}()

	tfs, err := cfg.ParsedTimeframes()
	if err != nil {
		slog.Error("parse timeframes failed", "error", err)
		os.Exit(1)
	}
	trendTFs, err := cfg.ParsedTrendTimeframes()
	if err != nil {
		slog.Error("parse trend timeframes failed", "error", err)
		os.Exit(1)
	}
	for _, tf := range tfs {
		slog.Info("timeframe configured", "interval", tf.Interval, "tolerance_pct", tf.TolerancePct, "lookback", tf.Lookback, "exclude", tf.Exclude, "trend_lines", slices.Contains(trendTFs, tf.Interval))
	}

	key := cfg.Exchange + ":" + cfg.MarketType
	switch key {
	case "binance:futures":
		runBinanceFutures(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	case "binance:spot":
		runBinanceSpot(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	case "bybit:linear":
		runBybitLinear(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	case "gate:futures":
		runGateFutures(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	case "gate:spot":
		runGateSpot(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	case "bybit:spot":
		runBybitSpot(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	case "okx:swap":
		runOkxSwap(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	case "okx:spot":
		runOkxSpot(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	case "aster:futures":
		runAsterFutures(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	case "aster:spot":
		runAsterSpot(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	case "bitget:futures":
		runBitgetFutures(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	case "bitget:spot":
		runBitgetSpot(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	case "hyperliquid:futures":
		runHyperliquidFutures(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	case "kucoin:futures":
		runKucoinFutures(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	case "kucoin:spot":
		runKucoinSpot(ctx, cfg, nc, repo, tfs, trendTFs, &ready)
	default:
		slog.Error("unsupported exchange/market", "key", key)
		os.Exit(1)
	}
}

func runBinanceFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBinanceSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.binance.futures",
		touch:     "level.touch.binance.futures",
		broken:    "level.broken.binance.futures",
		removed:   "level.removed.binance.futures",
		trend:     "trendline.snapshot.binance.futures",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.binance.futures", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

func runBybitLinear(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBybitSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.bybit.linear",
		touch:     "level.touch.bybit.linear",
		broken:    "level.broken.bybit.linear",
		removed:   "level.removed.bybit.linear",
		trend:     "trendline.snapshot.bybit.linear",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.bybit.linear", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

func runOkxSwap(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewOkxSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.okx.swap",
		touch:     "level.touch.okx.swap",
		broken:    "level.broken.okx.swap",
		removed:   "level.removed.okx.swap",
		trend:     "trendline.snapshot.okx.swap",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.okx.swap", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

type windowStore struct {
	mu      sync.RWMutex
	windows map[string][]detector.Candle
	maxSize int
}

func newWindowStore(maxSize int) *windowStore {
	return &windowStore{windows: make(map[string][]detector.Candle), maxSize: maxSize}
}

func windowKey(symbol, timeframe string) string {
	return symbol + "|" + timeframe
}

func (w *windowStore) seed(symbol, timeframe string, candles []detector.Candle) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(candles) > w.maxSize {
		candles = candles[len(candles)-w.maxSize:]
	}
	win := make([]detector.Candle, len(candles), w.maxSize)
	copy(win, candles)
	w.windows[windowKey(symbol, timeframe)] = win
}

func (w *windowStore) appendCandle(symbol, timeframe string, c detector.Candle) []detector.Candle {
	w.mu.Lock()
	defer w.mu.Unlock()
	k := windowKey(symbol, timeframe)
	win := w.windows[k]
	if cap(win) < w.maxSize {
		grown := make([]detector.Candle, len(win), w.maxSize)
		copy(grown, win)
		win = grown
	}
	if len(win) == w.maxSize {
		copy(win, win[1:])
		win[len(win)-1] = c
	} else {
		win = append(win, c)
	}
	w.windows[k] = win
	return win
}

func (w *windowStore) deleteSymbol(symbol string, tfs []config.Timeframe) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, tf := range tfs {
		delete(w.windows, windowKey(symbol, tf.Interval))
	}
}

func reconcileSymbols(ctx context.Context, cfg config.Config, repo *database.LevelsRepo, active []string) {
	if len(active) == 0 {
		slog.Warn("symbol reconciliation skipped: empty active set", "exchange", cfg.Exchange, "market_type", cfg.MarketType)
		return
	}

	stored, err := repo.DistinctSymbols(ctx, cfg.Exchange, cfg.MarketType)
	if err != nil {
		slog.Error("symbol reconciliation: list stored failed", "exchange", cfg.Exchange, "error", err)
		return
	}

	activeSet := make(map[string]struct{}, len(active))
	for _, s := range active {
		activeSet[s] = struct{}{}
	}

	var orphans []string
	for _, symbol := range stored {
		if _, ok := activeSet[symbol]; !ok {
			orphans = append(orphans, symbol)
		}
	}
	if len(orphans) == 0 {
		return
	}

	if err := repo.DeleteBySymbols(ctx, cfg.Exchange, cfg.MarketType, orphans); err != nil {
		slog.Error("symbol reconciliation: delete failed", "exchange", cfg.Exchange, "error", err)
		return
	}
	slog.Info("symbol reconciliation: pruned delisted symbols", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "pruned", len(orphans), "symbols", orphans)
}

type coldStartTimings struct {
	fetch     atomic.Int64
	levels    atomic.Int64
	reconcile atomic.Int64
	trend     atomic.Int64
	partials  atomic.Int64
	candles   atomic.Int64
}

func (t *coldStartTimings) add(phase *atomic.Int64, start time.Time) {
	phase.Add(int64(time.Since(start)))
}

func (t *coldStartTimings) seconds(phase *atomic.Int64) float64 {
	return time.Duration(phase.Load()).Seconds()
}

func coldStart(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, cache *stateCache, ws *windowStore, trendWs *windowStore, partials *partialStore, tfs []config.Timeframe, trendTFs []string, subj eventSubjects, symbolNames []string) {
	sem := make(chan struct{}, cfg.ColdStartConcurrency)
	var wg sync.WaitGroup

	var pricesMu sync.Mutex
	priceSymbols := make([]string, 0, len(symbolNames))
	priceValues := make([]float64, 0, len(symbolNames))
	timings := &coldStartTimings{}

	for start := 0; start < len(symbolNames); start += cfg.ColdStartBatchSymbols {
		end := min(start+cfg.ColdStartBatchSymbols, len(symbolNames))
		wg.Add(1)
		go func(batch []string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			byInterval, err := fetchBatchCandles(ctx, cfg, tfs, trendTFs, batch, timings)
			if err != nil {
				slog.Error("cold start batch fetch failed, falling back to per symbol", "symbols", len(batch), "error", err)
			}
			storedLevels, storedTrend, err := loadStoredState(ctx, cfg, repo, batch)
			if err != nil {
				slog.Error("cold start load stored state failed", "symbols", len(batch), "error", err)
				return
			}

			for _, symbol := range batch {
				var candlesByInterval map[string][]candleResponse
				if byInterval != nil {
					candlesByInterval = make(map[string][]candleResponse, len(tfs))
					for interval, bySymbol := range byInterval {
						candlesByInterval[interval] = bySymbol[symbol]
					}
				} else {
					candlesByInterval, err = fetchSymbolCandles(ctx, cfg, tfs, trendTFs, symbol, timings)
					if err != nil {
						slog.Error("cold start failed", "symbol", symbol, "error", err)
						continue
					}
				}

				lastClose, err := coldStartSymbol(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbol, timings, candlesByInterval, groupLevelsByTimeframe(storedLevels[symbol]), groupTrendByTimeframe(storedTrend[symbol]))
				if err != nil {
					slog.Error("cold start failed", "symbol", symbol, "error", err)
					continue
				}
				if lastClose <= 0 {
					continue
				}
				pricesMu.Lock()
				priceSymbols = append(priceSymbols, symbol)
				priceValues = append(priceValues, lastClose)
				pricesMu.Unlock()
			}
		}(symbolNames[start:end])
	}
	wg.Wait()

	if err := repo.UpsertSymbolPrices(ctx, cfg.Exchange, cfg.MarketType, priceSymbols, priceValues); err != nil {
		slog.Error("upsert symbol prices failed", "symbols", len(priceSymbols), "error", err)
	}
	slog.Info("cold start complete", "symbols", len(symbolNames),
		"candles", timings.candles.Load(),
		"fetch_cpu_s", timings.seconds(&timings.fetch),
		"levels_cpu_s", timings.seconds(&timings.levels),
		"reconcile_cpu_s", timings.seconds(&timings.reconcile),
		"trend_cpu_s", timings.seconds(&timings.trend),
		"partials_cpu_s", timings.seconds(&timings.partials))
}

func coldStartLimit(cfg config.Config, tf config.Timeframe, trendTFs []string) int {
	limit := cfg.WindowSize
	if slices.Contains(trendTFs, tf.Interval) && cfg.TrendWindowSize > limit {
		limit = cfg.TrendWindowSize
	}
	return limit
}

func fetchSymbolCandles(ctx context.Context, cfg config.Config, tfs []config.Timeframe, trendTFs []string, symbol string, timings *coldStartTimings) (map[string][]candleResponse, error) {
	candlesByInterval := make(map[string][]candleResponse, len(tfs))
	for _, tf := range tfs {
		fetchStart := time.Now()
		candles, err := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, symbol, tf.Interval, coldStartLimit(cfg, tf, trendTFs))
		timings.add(&timings.fetch, fetchStart)
		if err != nil {
			return nil, fmt.Errorf("fetch candles %s %s: %w", symbol, tf.Interval, err)
		}
		candlesByInterval[tf.Interval] = candles
	}
	return candlesByInterval, nil
}

func loadStoredState(ctx context.Context, cfg config.Config, repo *database.LevelsRepo, symbols []string) (map[string][]database.Level, map[string][]database.TrendLine, error) {
	levels, err := repo.LoadLevelsBySymbols(ctx, cfg.Exchange, cfg.MarketType, symbols)
	if err != nil {
		return nil, nil, fmt.Errorf("load levels: %w", err)
	}
	trend, err := repo.LoadTrendLinesBySymbols(ctx, cfg.Exchange, cfg.MarketType, symbols)
	if err != nil {
		return nil, nil, fmt.Errorf("load trend lines: %w", err)
	}
	return levels, trend, nil
}

func coldStartSymbol(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, cache *stateCache, ws *windowStore, trendWs *windowStore, partials *partialStore, tfs []config.Timeframe, trendTFs []string, subj eventSubjects, symbol string, timings *coldStartTimings, candlesByInterval map[string][]candleResponse, storedLevels map[string][]database.Level, storedTrend map[string][]database.TrendLine) (float64, error) {
	windows := make(map[string][]detector.Candle, len(tfs))
	var lastClose float64

	for _, tf := range tfs {
		withTrendLines := slices.Contains(trendTFs, tf.Interval)

		candles := candlesByInterval[tf.Interval]
		timings.candles.Add(int64(len(candles)))
		if len(candles) == 0 {
			continue
		}

		full := toDetectorCandles(candles)
		window := full
		if len(window) > cfg.WindowSize {
			window = window[len(window)-cfg.WindowSize:]
		}
		windows[tf.Interval] = window
		ws.seed(symbol, tf.Interval, window)
		if withTrendLines {
			trendWs.seed(symbol, tf.Interval, full)
		}

		lastClose = window[len(window)-1].Close

		levelsStart := time.Now()
		snapshot := detector.ComputeLevels(window, tf.Lookback, tf.Exclude, tf.TolerancePct)
		timings.add(&timings.levels, levelsStart)

		reconcileStart := time.Now()
		reconcileWithLevels(ctx, cfg, nc, repo, cache, symbol, tf.Interval, tf.TolerancePct, snapshot, false, subj, storedLevels[tf.Interval])
		timings.add(&timings.reconcile, reconcileStart)

		if withTrendLines {
			trendStart := time.Now()
			cache.setTrend(symbol, tf.Interval, storedTrend[tf.Interval])
			replaceTrendLines(ctx, cfg, nc, repo, cache, symbol, tf.Interval, full, false, subj)
			timings.add(&timings.trend, trendStart)
		}
	}

	partialsStart := time.Now()
	seedPartials(ctx, cfg, nc, repo, cache, partials, tfs, windows, subj, symbol)
	timings.add(&timings.partials, partialsStart)
	return lastClose, nil
}

func seedPartials(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, cache *stateCache, partials *partialStore, tfs []config.Timeframe, windows map[string][]detector.Candle, subj eventSubjects, symbol string) {
	ordered := make([]config.Timeframe, len(tfs))
	copy(ordered, tfs)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].IntervalMs < ordered[j].IntervalMs })

	nowMs := time.Now().UnixMilli()
	checks := make([]partialCheck, 0, len(ordered))

	for i := 1; i < len(ordered); i++ {
		tf := ordered[i]
		source := ordered[i-1]
		bucketStart := nowMs - nowMs%tf.IntervalMs

		bar, ok := aggregateFrom(windows[source.Interval], bucketStart)
		if lower, lowerOK := partials.get(symbol, source.Interval); lowerOK && lower.OpenTime.UnixMilli() >= bucketStart {
			bar = mergeBars(bar, ok, lower)
			ok = true
		}
		if !ok {
			continue
		}

		bar.OpenTime = time.UnixMilli(bucketStart)
		partials.seed(symbol, tf.Interval, bar)
		checks = append(checks, partialCheck{tf: tf, bar: bar, breakoutTime: bar.OpenTime})
	}
	checkPartialBreakoutsBatch(ctx, cfg, nc, repo, cache, symbol, checks, false, subj)
}

func aggregateFrom(candles []detector.Candle, bucketStart int64) (detector.Candle, bool) {
	var bar detector.Candle
	found := false
	for _, c := range candles {
		if c.OpenTime.UnixMilli() < bucketStart {
			continue
		}
		if !found {
			bar = c
			found = true
			continue
		}
		if c.High > bar.High {
			bar.High = c.High
		}
		if c.Low < bar.Low {
			bar.Low = c.Low
		}
		bar.Close = c.Close
	}
	return bar, found
}

func mergeBars(bar detector.Candle, hasBar bool, other detector.Candle) detector.Candle {
	if !hasBar {
		return other
	}
	if other.High > bar.High {
		bar.High = other.High
	}
	if other.Low < bar.Low {
		bar.Low = other.Low
	}
	bar.Close = other.Close
	return bar
}

func subscribeCandleClosed(ctx context.Context, nc *nats.Conn, subject string, cfg config.Config, repo *database.LevelsRepo, cache *stateCache, ws *windowStore, trendWs *windowStore, partials *partialStore, store *symbols.Store, tfs []config.Timeframe, trendTFs []string, subj eventSubjects) {
	prices := newPriceBuffer()
	go prices.flushLoop(ctx, cfg, repo)

	handle := newCandleClosedHandler(ctx, nc, cfg, repo, cache, ws, trendWs, partials, prices, tfs, trendTFs, subj)
	if _, err := nc.Subscribe(subject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		if _, ok := store.Get(ev.Symbol); !ok {
			return
		}
		handle(ev)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}
}

func newCandleClosedHandler(ctx context.Context, nc *nats.Conn, cfg config.Config, repo *database.LevelsRepo, cache *stateCache, ws *windowStore, trendWs *windowStore, partials *partialStore, prices *priceBuffer, tfs []config.Timeframe, trendTFs []string, subj eventSubjects) func(candleEvent) {
	tfByInterval := make(map[string]config.Timeframe, len(tfs))
	base := tfs[0]
	for _, tf := range tfs {
		tfByInterval[tf.Interval] = tf
		if tf.IntervalMs < base.IntervalMs {
			base = tf
		}
	}

	return func(ev candleEvent) {
		tf, ok := tfByInterval[ev.Interval]
		if !ok {
			return
		}

		window := ws.appendCandle(ev.Symbol, ev.Interval, detector.Candle{
			OpenTime: time.UnixMilli(ev.OpenTime),
			High:     ev.High,
			Low:      ev.Low,
			Close:    ev.Close,
		})

		prices.set(ev.Symbol, ev.Close)

		snapshot := detector.ComputeLevels(window, tf.Lookback, tf.Exclude, tf.TolerancePct)
		reconcile(ctx, cfg, nc, repo, cache, ev.Symbol, tf.Interval, tf.TolerancePct, snapshot, true, subj)
		if slices.Contains(trendTFs, tf.Interval) {
			trendWindow := trendWs.appendCandle(ev.Symbol, tf.Interval, detector.Candle{
				OpenTime: time.UnixMilli(ev.OpenTime),
				High:     ev.High,
				Low:      ev.Low,
				Close:    ev.Close,
			})
			replaceTrendLines(ctx, cfg, nc, repo, cache, ev.Symbol, tf.Interval, trendWindow, true, subj)
		}

		if ev.Interval != base.Interval {
			return
		}
		checks := make([]partialCheck, 0, len(tfs))
		for _, higher := range tfs {
			if higher.IntervalMs <= base.IntervalMs {
				continue
			}
			bar, expanded := partials.update(ev.Symbol, higher, ev)
			if !expanded {
				continue
			}
			checks = append(checks, partialCheck{tf: higher, bar: bar, breakoutTime: time.UnixMilli(ev.OpenTime)})
		}
		checkPartialBreakoutsBatch(ctx, cfg, nc, repo, cache, ev.Symbol, checks, true, subj)
	}
}

type partialStore struct {
	mu   sync.Mutex
	bars map[string]detector.Candle
}

func newPartialStore() *partialStore {
	return &partialStore{bars: make(map[string]detector.Candle)}
}

func (p *partialStore) update(symbol string, tf config.Timeframe, ev candleEvent) (detector.Candle, bool) {
	bucketStart := ev.OpenTime - ev.OpenTime%tf.IntervalMs

	p.mu.Lock()
	defer p.mu.Unlock()

	key := windowKey(symbol, tf.Interval)
	current, ok := p.bars[key]
	if !ok || current.OpenTime.UnixMilli() != bucketStart {
		bar := detector.Candle{
			OpenTime: time.UnixMilli(bucketStart),
			High:     ev.High,
			Low:      ev.Low,
			Close:    ev.Close,
		}
		p.bars[key] = bar
		return bar, true
	}

	expanded := ev.High > current.High || ev.Low < current.Low
	if ev.High > current.High {
		current.High = ev.High
	}
	if ev.Low < current.Low {
		current.Low = ev.Low
	}
	current.Close = ev.Close
	p.bars[key] = current
	return current, expanded
}

func (p *partialStore) seed(symbol, timeframe string, bar detector.Candle) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.bars[windowKey(symbol, timeframe)] = bar
}

func (p *partialStore) get(symbol, timeframe string) (detector.Candle, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	bar, ok := p.bars[windowKey(symbol, timeframe)]
	return bar, ok
}

func (p *partialStore) deleteSymbol(symbol string, tfs []config.Timeframe) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, tf := range tfs {
		delete(p.bars, windowKey(symbol, tf.Interval))
	}
}

type partialCheck struct {
	tf           config.Timeframe
	bar          detector.Candle
	breakoutTime time.Time
}

func checkPartialBreakoutsBatch(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, cache *stateCache, symbol string, checks []partialCheck, emit bool, subj eventSubjects) {
	if len(checks) == 0 {
		return
	}
	byTimeframe := make(map[string][]database.Level, len(checks))
	var missing []string
	for _, check := range checks {
		if levels, ok := cache.levelsFor(symbol, check.tf.Interval); ok {
			byTimeframe[check.tf.Interval] = levels
		} else {
			missing = append(missing, check.tf.Interval)
		}
	}
	if len(missing) > 0 {
		loaded, err := repo.LoadLevelsByTimeframes(ctx, cfg.Exchange, cfg.MarketType, symbol, missing)
		if err != nil {
			slog.Error("load levels failed", "symbol", symbol, "timeframes", missing, "error", err)
			return
		}
		for _, tf := range missing {
			byTimeframe[tf] = loaded[tf]
			cache.setLevels(symbol, tf, loaded[tf])
		}
	}
	for _, check := range checks {
		checkPartialBreakouts(ctx, cfg, nc, repo, cache, symbol, check.tf, check.bar, check.breakoutTime, emit, subj, byTimeframe[check.tf.Interval])
	}
}

func checkPartialBreakouts(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, cache *stateCache, symbol string, tf config.Timeframe, bar detector.Candle, breakoutTime time.Time, emit bool, subj eventSubjects, levels []database.Level) {
	for _, lvl := range levels {
		if lvl.Breakout || !bar.OpenTime.After(lvl.LevelTimestamp) {
			continue
		}
		threshold := lvl.Price * tf.TolerancePct / 100.0
		broken := (lvl.Side == string(detector.SideResistance) && bar.High > lvl.Price+threshold) ||
			(lvl.Side == string(detector.SideSupport) && bar.Low < lvl.Price-threshold)
		if !broken {
			continue
		}

		lvl.Breakout = true
		lvl.BreakoutTimestamp = &breakoutTime
		if err := repo.UpdateLevel(ctx, lvl); err != nil {
			cache.dropLevels(symbol, tf.Interval)
			slog.Error("update level failed", "symbol", symbol, "timeframe", tf.Interval, "error", err)
			continue
		}
		cache.replaceLevel(symbol, tf.Interval, lvl)

		if emit {
			publishJSON(nc, subj.broken, levelBrokenEvent{
				Symbol:            symbol,
				Exchange:          cfg.Exchange,
				MarketType:        cfg.MarketType,
				Timeframe:         tf.Interval,
				Side:              lvl.Side,
				Price:             lvl.Price,
				BreakoutTimestamp: breakoutTime.UnixMilli(),
			})
		}
	}
}

func reconcile(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, cache *stateCache, symbol, timeframe string, tolerancePct float64, snapshot []detector.Level, emit bool, subj eventSubjects) {
	dbLevels, ok := cache.levelsFor(symbol, timeframe)
	if !ok {
		var err error
		dbLevels, err = repo.LoadLevels(ctx, cfg.Exchange, cfg.MarketType, symbol, timeframe)
		if err != nil {
			slog.Error("load levels failed", "symbol", symbol, "timeframe", timeframe, "error", err)
			return
		}
	}
	reconcileWithLevels(ctx, cfg, nc, repo, cache, symbol, timeframe, tolerancePct, snapshot, emit, subj, dbLevels)
}

func reconcileWithLevels(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, cache *stateCache, symbol, timeframe string, tolerancePct float64, snapshot []detector.Level, emit bool, subj eventSubjects, dbLevels []database.Level) {
	consumed := make([]bool, len(dbLevels))
	var inserts, updates, kept []database.Level
	var confirmed []levelConfirmedEvent
	insertKeys := make(map[string]struct{})

	for _, snap := range snapshot {
		best := -1
		bestDist := 0.0
		for i := range dbLevels {
			if consumed[i] || dbLevels[i].Side != string(snap.Side) {
				continue
			}
			dist := math.Abs(snap.Price-dbLevels[i].Price) / dbLevels[i].Price * 100.0
			if dist <= tolerancePct && (best == -1 || dist < bestDist) {
				best = i
				bestDist = dist
			}
		}

		if best == -1 {
			lvl := database.Level{
				Exchange:          cfg.Exchange,
				MarketType:        cfg.MarketType,
				Symbol:            symbol,
				Side:              string(snap.Side),
				Timeframe:         timeframe,
				Price:             snap.Price,
				LevelTimestamp:    snap.FirstPivot,
				TouchCount:        snap.TouchCount,
				Touches:           snap.Touches,
				Breakout:          snap.Breakout,
				BreakoutTimestamp: snap.BreakoutTime,
			}
			key := lvl.Side + "|" + strconv.FormatInt(lvl.LevelTimestamp.UnixMilli(), 10)
			if _, dup := insertKeys[key]; dup {
				slog.Warn("duplicate level key skipped", "symbol", symbol, "timeframe", timeframe, "side", lvl.Side)
				continue
			}
			insertKeys[key] = struct{}{}
			inserts = append(inserts, lvl)
			if emit {
				confirmed = append(confirmed, levelConfirmedEvent{
					Symbol:         symbol,
					Exchange:       cfg.Exchange,
					MarketType:     cfg.MarketType,
					Timeframe:      timeframe,
					TolerancePct:   tolerancePct,
					Side:           string(snap.Side),
					Price:          snap.Price,
					LevelTimestamp: snap.FirstPivot.UnixMilli(),
					TouchCount:     snap.TouchCount,
				})
			}
			continue
		}

		db := dbLevels[best]
		consumed[best] = true

		if emit {
			var lastKnown time.Time
			if len(db.Touches) > 0 {
				lastKnown = db.Touches[len(db.Touches)-1]
			}
			for _, t := range snap.Touches {
				if t.After(lastKnown) {
					publishJSON(nc, subj.touch, levelTouchEvent{
						Symbol:         symbol,
						Exchange:       cfg.Exchange,
						MarketType:     cfg.MarketType,
						Timeframe:      timeframe,
						Side:           string(snap.Side),
						LevelPrice:     snap.Price,
						CandleOpenTime: t.UnixMilli(),
						TouchCount:     snap.TouchCount,
					})
				}
			}
			if snap.Breakout && !db.Breakout && snap.BreakoutTime != nil {
				publishJSON(nc, subj.broken, levelBrokenEvent{
					Symbol:            symbol,
					Exchange:          cfg.Exchange,
					MarketType:        cfg.MarketType,
					Timeframe:         timeframe,
					Side:              string(snap.Side),
					Price:             snap.Price,
					BreakoutTimestamp: snap.BreakoutTime.UnixMilli(),
				})
			}
		}

		next := db
		next.Price = snap.Price
		next.LevelTimestamp = snap.FirstPivot
		next.TouchCount = snap.TouchCount
		next.Touches = snap.Touches
		next.Breakout = snap.Breakout
		next.BreakoutTimestamp = snap.BreakoutTime
		if !database.LevelUnchanged(db, next) {
			updates = append(updates, next)
		}
		kept = append(kept, next)
	}

	var stale []int64
	for i := range dbLevels {
		if consumed[i] {
			continue
		}
		stale = append(stale, dbLevels[i].ID)
		if emit {
			publishJSON(nc, subj.removed, levelRemovedEvent{
				Symbol:     symbol,
				Exchange:   cfg.Exchange,
				MarketType: cfg.MarketType,
				Timeframe:  timeframe,
				Side:       dbLevels[i].Side,
				Price:      dbLevels[i].Price,
			})
		}
	}
	stored, err := repo.ApplyLevelChanges(ctx, inserts, updates, stale)
	if err != nil {
		cache.dropLevels(symbol, timeframe)
		slog.Error("apply level changes failed", "symbol", symbol, "timeframe", timeframe, "error", err)
		return
	}
	conflicted := false
	for i := range inserts {
		if stored[i] == 0 {
			conflicted = true
			continue
		}
		inserts[i].ID = stored[i]
		kept = append(kept, inserts[i])
	}
	if conflicted {
		cache.dropLevels(symbol, timeframe)
	} else {
		cache.setLevels(symbol, timeframe, kept)
	}
	for i, ev := range confirmed {
		if i < len(stored) && stored[i] == 0 {
			slog.Warn("level insert conflicted, skipped", "symbol", symbol, "timeframe", timeframe, "side", ev.Side)
			continue
		}
		publishJSON(nc, subj.confirmed, ev)
	}
}

func handleChanges(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, cache *stateCache, ws *windowStore, trendWs *windowStore, partials *partialStore, store *symbols.Store, tfs []config.Timeframe, trendTFs []string, subj eventSubjects, changes <-chan symbols.SymbolChange) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				timings := &coldStartTimings{}
				var lastClose float64
				candlesByInterval, err := fetchSymbolCandles(ctx, cfg, tfs, trendTFs, change.Symbol, timings)
				var storedLevels map[string][]database.Level
				var storedTrend map[string][]database.TrendLine
				if err == nil {
					storedLevels, storedTrend, err = loadStoredState(ctx, cfg, repo, []string{change.Symbol})
				}
				if err == nil {
					lastClose, err = coldStartSymbol(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, change.Symbol, timings, candlesByInterval, groupLevelsByTimeframe(storedLevels[change.Symbol]), groupTrendByTimeframe(storedTrend[change.Symbol]))
				}
				if err != nil {
					slog.Error("cold start new symbol failed", "symbol", change.Symbol, "error", err)
				} else if lastClose > 0 {
					if err := repo.UpsertSymbolPrice(ctx, cfg.Exchange, cfg.MarketType, change.Symbol, lastClose); err != nil {
						slog.Error("upsert symbol price failed", "symbol", change.Symbol, "error", err)
					}
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				ws.deleteSymbol(change.Symbol, tfs)
				trendWs.deleteSymbol(change.Symbol, tfs)
				partials.deleteSymbol(change.Symbol, tfs)
				cache.deleteSymbol(change.Symbol, tfs)
				if err := repo.DeleteBySymbols(ctx, cfg.Exchange, cfg.MarketType, []string{change.Symbol}); err != nil {
					slog.Error("delete delisted symbol failed", "symbol", change.Symbol, "error", err)
				}
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func replaceTrendLines(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, cache *stateCache, symbol, timeframe string, window []detector.Candle, emit bool, subj eventSubjects) {
	lines := detector.ComputeTrendLines(window, cfg.TrendZigzagPct, cfg.TrendMinBars, cfg.TrendMinPoints, cfg.TrendTolerancePct, cfg.TrendMaxPerSide)
	dbLines := make([]database.TrendLine, len(lines))
	for i, l := range lines {
		dbLines[i] = database.TrendLine{
			Exchange:    cfg.Exchange,
			MarketType:  cfg.MarketType,
			Symbol:      symbol,
			Timeframe:   timeframe,
			Side:        string(l.Side),
			Slope:       l.Slope,
			StartTime:   l.Start.Time,
			StartPrice:  l.Start.Price,
			EndTime:     l.End.Time,
			EndPrice:    l.End.Price,
			TouchCount:  l.TouchCount,
			Touches:     l.Touches,
			TouchPrices: l.TouchPrices,
		}
	}
	stored, ok := cache.trendFor(symbol, timeframe)
	if !ok {
		var err error
		stored, err = repo.LoadTrendLines(ctx, cfg.Exchange, cfg.MarketType, symbol, timeframe)
		if err != nil {
			slog.Error("load trend lines failed", "symbol", symbol, "timeframe", timeframe, "error", err)
			return
		}
	}
	ids, err := repo.ReplaceTrendLines(ctx, cfg.Exchange, cfg.MarketType, symbol, timeframe, stored, dbLines)
	if err != nil {
		cache.dropTrend(symbol, timeframe)
		slog.Error("replace trend lines failed", "symbol", symbol, "timeframe", timeframe, "error", err)
		return
	}
	for i := range dbLines {
		dbLines[i].ID = ids[i]
	}
	cache.setTrend(symbol, timeframe, dbLines)

	if !emit {
		return
	}

	snapshot := trendSnapshotEvent{
		Symbol:     symbol,
		Exchange:   cfg.Exchange,
		MarketType: cfg.MarketType,
		Timeframe:  timeframe,
		Lines:      make([]trendLineEvent, len(lines)),
	}
	for i, l := range lines {
		touches := make([]trendPointEvent, len(l.Touches))
		for j := range l.Touches {
			price := 0.0
			if j < len(l.TouchPrices) {
				price = l.TouchPrices[j]
			}
			touches[j] = trendPointEvent{
				Time:  l.Touches[j].UTC().Format(trendTimeLayout),
				Price: price,
			}
		}
		snapshot.Lines[i] = trendLineEvent{
			ID:         ids[i],
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Symbol:     symbol,
			Timeframe:  timeframe,
			Side:       string(l.Side),
			Slope:      l.Slope,
			Start:      trendPointEvent{Time: l.Start.Time.UTC().Format(trendTimeLayout), Price: l.Start.Price},
			End:        trendPointEvent{Time: l.End.Time.UTC().Format(trendTimeLayout), Price: l.End.Price},
			TouchCount: l.TouchCount,
			Touches:    touches,
		}
	}
	publishJSON(nc, subj.trend, snapshot)
}

func toDetectorCandles(candles []candleResponse) []detector.Candle {
	out := make([]detector.Candle, len(candles))
	for i, c := range candles {
		out[i] = detector.Candle{
			OpenTime: time.UnixMilli(c.OpenTime),
			High:     c.High,
			Low:      c.Low,
			Close:    c.Close,
		}
	}
	return out
}

func fetchBatchCandles(ctx context.Context, cfg config.Config, tfs []config.Timeframe, trendTFs []string, symbols []string, timings *coldStartTimings) (map[string]map[string][]candleResponse, error) {
	byInterval := make(map[string]map[string][]candleResponse, len(tfs))
	for _, tf := range tfs {
		fetchStart := time.Now()
		bySymbol, err := fetchCandlesBatch(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, tf.Interval, coldStartLimit(cfg, tf, trendTFs), symbols)
		timings.add(&timings.fetch, fetchStart)
		if err != nil {
			return nil, fmt.Errorf("fetch candles batch %s: %w", tf.Interval, err)
		}
		byInterval[tf.Interval] = bySymbol
	}
	return byInterval, nil
}

var coldStartClient = &http.Client{Transport: &http.Transport{DisableCompression: true}}

func fetchCandlesBatch(ctx context.Context, baseURL, exchange, marketType, interval string, limit int, symbols []string) (map[string][]candleResponse, error) {
	body, err := json.Marshal(struct {
		Interval string   `json:"interval"`
		Limit    int      `json:"limit"`
		Symbols  []string `json:"symbols"`
	}{Interval: interval, Limit: limit, Symbols: symbols})
	if err != nil {
		return nil, fmt.Errorf("marshal batch request: %w", err)
	}

	url := fmt.Sprintf("%s/api/v1/candles/%s/%s/batch", baseURL, exchange, marketType)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := coldStartClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch candles batch: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	var bySymbol map[string][]candleResponse
	if err := json.NewDecoder(resp.Body).Decode(&bySymbol); err != nil {
		return nil, fmt.Errorf("decode candles batch: %w", err)
	}
	return bySymbol, nil
}

func fetchCandles(ctx context.Context, baseURL, exchange, marketType, symbol, interval string, limit int) ([]candleResponse, error) {
	url := fmt.Sprintf("%s/api/v1/candles/%s/%s/%s?interval=%s&limit=%d", baseURL, exchange, marketType, symbol, interval, limit)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch candles: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	var candles []candleResponse
	if err := json.NewDecoder(resp.Body).Decode(&candles); err != nil {
		return nil, fmt.Errorf("decode candles: %w", err)
	}
	return candles, nil
}

func publishJSON(nc *nats.Conn, subject string, event any) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("marshal event failed", "subject", subject, "error", err)
		return
	}
	if err := nc.Publish(subject, data); err != nil {
		slog.Error("publish event failed", "subject", subject, "error", err)
	}
}

func runBinanceSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBinanceSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.binance.spot",
		touch:     "level.touch.binance.spot",
		broken:    "level.broken.binance.spot",
		removed:   "level.removed.binance.spot",
		trend:     "trendline.snapshot.binance.spot",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.binance.spot", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

func runBybitSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBybitSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.bybit.spot",
		touch:     "level.touch.bybit.spot",
		broken:    "level.broken.bybit.spot",
		removed:   "level.removed.bybit.spot",
		trend:     "trendline.snapshot.bybit.spot",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.bybit.spot", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

func runOkxSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewOkxSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.okx.spot",
		touch:     "level.touch.okx.spot",
		broken:    "level.broken.okx.spot",
		removed:   "level.removed.okx.spot",
		trend:     "trendline.snapshot.okx.spot",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.okx.spot", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

func runGateSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewGateSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.gate.spot",
		touch:     "level.touch.gate.spot",
		broken:    "level.broken.gate.spot",
		removed:   "level.removed.gate.spot",
		trend:     "trendline.snapshot.gate.spot",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.gate.spot", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

func runGateFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewGateSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.gate.futures",
		touch:     "level.touch.gate.futures",
		broken:    "level.broken.gate.futures",
		removed:   "level.removed.gate.futures",
		trend:     "trendline.snapshot.gate.futures",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.gate.futures", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

type priceBuffer struct {
	mu      sync.Mutex
	pending map[string]float64
}

func newPriceBuffer() *priceBuffer {
	return &priceBuffer{pending: make(map[string]float64)}
}

func (p *priceBuffer) set(symbol string, close float64) {
	p.mu.Lock()
	p.pending[symbol] = close
	p.mu.Unlock()
}

func (p *priceBuffer) take() ([]string, []float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.pending) == 0 {
		return nil, nil
	}
	symbols := make([]string, 0, len(p.pending))
	closes := make([]float64, 0, len(p.pending))
	for symbol, close := range p.pending {
		symbols = append(symbols, symbol)
		closes = append(closes, close)
	}
	p.pending = make(map[string]float64, len(p.pending))
	return symbols, closes
}

func (p *priceBuffer) flush(ctx context.Context, cfg config.Config, repo *database.LevelsRepo) {
	symbols, closes := p.take()
	if len(symbols) == 0 {
		return
	}
	if err := repo.UpsertSymbolPrices(ctx, cfg.Exchange, cfg.MarketType, symbols, closes); err != nil {
		slog.Error("upsert symbol prices failed", "count", len(symbols), "error", err)
	}
}

func (p *priceBuffer) flushLoop(ctx context.Context, cfg config.Config, repo *database.LevelsRepo) {
	interval := time.Duration(cfg.PriceFlushSeconds * float64(time.Second))
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			flushCtx, cancel := context.WithTimeout(context.Background(), interval)
			p.flush(flushCtx, cfg, repo)
			cancel()
			return
		case <-ticker.C:
			p.flush(ctx, cfg, repo)
		}
	}
}

func runAsterFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewAsterSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.aster.futures",
		touch:     "level.touch.aster.futures",
		broken:    "level.broken.aster.futures",
		removed:   "level.removed.aster.futures",
		trend:     "trendline.snapshot.aster.futures",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.aster.futures", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

func runAsterSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewAsterSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.aster.spot",
		touch:     "level.touch.aster.spot",
		broken:    "level.broken.aster.spot",
		removed:   "level.removed.aster.spot",
		trend:     "trendline.snapshot.aster.spot",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.aster.spot", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

func runBitgetFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBitgetSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.bitget.futures",
		touch:     "level.touch.bitget.futures",
		broken:    "level.broken.bitget.futures",
		removed:   "level.removed.bitget.futures",
		trend:     "trendline.snapshot.bitget.futures",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.bitget.futures", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

func runBitgetSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBitgetSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.bitget.spot",
		touch:     "level.touch.bitget.spot",
		broken:    "level.broken.bitget.spot",
		removed:   "level.removed.bitget.spot",
		trend:     "trendline.snapshot.bitget.spot",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.bitget.spot", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

func runHyperliquidFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewHyperliquidSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.hyperliquid.futures",
		touch:     "level.touch.hyperliquid.futures",
		broken:    "level.broken.hyperliquid.futures",
		removed:   "level.removed.hyperliquid.futures",
		trend:     "trendline.snapshot.hyperliquid.futures",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.hyperliquid.futures", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

func runKucoinFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewKucoinSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.kucoin.futures",
		touch:     "level.touch.kucoin.futures",
		broken:    "level.broken.kucoin.futures",
		removed:   "level.removed.kucoin.futures",
		trend:     "trendline.snapshot.kucoin.futures",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.kucoin.futures", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

func runKucoinSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.LevelsRepo, tfs []config.Timeframe, trendTFs []string, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewKucoinSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	ws := newWindowStore(cfg.WindowSize)
	trendWs := newWindowStore(cfg.TrendWindowSize)
	subj := eventSubjects{
		confirmed: "level.confirmed.kucoin.spot",
		touch:     "level.touch.kucoin.spot",
		broken:    "level.broken.kucoin.spot",
		removed:   "level.removed.kucoin.spot",
		trend:     "trendline.snapshot.kucoin.spot",
	}

	reconcileSymbols(ctx, cfg, repo, symbolNames)

	partials := newPartialStore()
	cache := newStateCache()
	coldStart(ctx, cfg, nc, repo, cache, ws, trendWs, partials, tfs, trendTFs, subj, symbolNames)
	subscribeCandleClosed(ctx, nc, "candle.closed.kucoin.spot", cfg, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj)
	go handleChanges(ctx, cfg, nc, repo, cache, ws, trendWs, partials, store, tfs, trendTFs, subj, ss.OnChange())

	ready.Store(true)
	slog.Info("levels started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}
