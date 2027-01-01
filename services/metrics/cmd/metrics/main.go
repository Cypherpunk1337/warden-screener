package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"warden/services/metrics/internal/calculator"
	"warden/services/metrics/internal/config"
	"warden/services/metrics/internal/database"
	"warden/services/metrics/internal/stream"
	"warden/services/metrics/internal/symbols"
	"warden/services/metrics/internal/trades"
	"warden/services/metrics/internal/window"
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

type candleResponse struct {
	Symbol             string   `json:"symbol"`
	OpenTime           int64    `json:"open_time"`
	CloseTime          int64    `json:"close_time"`
	Open               float64  `json:"open"`
	High               float64  `json:"high"`
	Low                float64  `json:"low"`
	Close              float64  `json:"close"`
	VolumeUSDT         float64  `json:"volume_usdt"`
	TradeCount         *int64   `json:"trade_count"`
	TakerBuyVolumeUSDT *float64 `json:"taker_buy_volume_usdt"`
}

type tickerMetricsEvent struct {
	Symbol        string  `json:"symbol"`
	BaseAsset     string  `json:"base_asset"`
	Exchange      string  `json:"exchange"`
	MarketType    string  `json:"market_type"`
	Volume24hUSDT float64 `json:"volume24h_usdt"`
	Change24hPct  float64 `json:"change24h_pct"`
	TradeCount24h *int64  `json:"trade_count_24h"`
	UpdatedAt     int64   `json:"updated_at"`
}

type candleMetricsEvent struct {
	Symbol      string   `json:"symbol"`
	BaseAsset   string   `json:"base_asset"`
	Exchange    string   `json:"exchange"`
	MarketType  string   `json:"market_type"`
	NATR        *float64 `json:"natr"`
	NATR1m30    *float64 `json:"natr_1m_30"`
	NATR5m14    *float64 `json:"natr_5m_14"`
	Correlation *float64 `json:"correlation"`
	Range5m     *float64 `json:"range_5m"`
	UpdatedAt   int64    `json:"updated_at"`
}

type tickerPending struct {
	volume24hUSDT float64
	change24hPct  float64
	tradeCount24h *int64
}

type symbolCalcs struct {
	natr        *calculator.NatrCalculator
	natr1m30    *calculator.NatrCalculator
	natr5m14    *calculator.NatrCalculator
	bar5m       bar5m
	correlation *calculator.CorrelationCalculator
	range5m     *calculator.Range5mCalculator
	version     uint64
}

type cachedCalcs struct {
	calcs       *symbolCalcs
	version     uint64
	natr        *float64
	natr1m30    *float64
	natr5m14    *float64
	correlation *float64
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	cfg, err := config.FromEnv()
	if err != nil {
		slog.Error("config load failed", "error", err)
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

	repo := database.NewMetricsRepo(pool)
	candleMetrics := newCandleMetricsBuffer(repo, cfg.Exchange, cfg.MarketType)
	go candleMetrics.flushLoop(ctx, cfg.FlushInterval)

	var ready atomic.Bool
	if cfg.PprofAddr != "" {
		runtime.SetMutexProfileFraction(5)
		runtime.SetBlockProfileRate(100000)
		pprofMux := http.NewServeMux()
		pprofMux.HandleFunc("GET /debug/pprof/", pprof.Index)
		pprofMux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
		pprofMux.HandleFunc("GET /debug/pprof/mutex", pprof.Index)
		pprofMux.HandleFunc("GET /debug/pprof/block", pprof.Index)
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

	key := cfg.Exchange + ":" + cfg.MarketType
	switch key {
	case "binance:futures":
		runBinanceFutures(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	case "binance:spot":
		runBinanceSpot(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	case "bybit:linear":
		runBybitLinear(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	case "gate:spot":
		runGateSpot(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	case "bybit:spot":
		runBybitSpot(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	case "okx:swap":
		runOkxSwap(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	case "gate:futures":
		runGateFutures(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	case "okx:spot":
		runOkxSpot(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	case "aster:futures":
		runAsterFutures(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	case "aster:spot":
		runAsterSpot(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	case "bitget:futures":
		runBitgetFutures(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	case "bitget:spot":
		runBitgetSpot(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	case "hyperliquid:futures":
		runHyperliquidFutures(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	case "kucoin:futures":
		runKucoinFutures(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	case "kucoin:spot":
		runKucoinSpot(ctx, cfg, nc, repo, candleMetrics, pool, &ready)
	default:
		slog.Error("unsupported exchange/market", "key", key)
		os.Exit(1)
	}
}

func runBinanceFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTCUSDT"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		subscribeFunding(nc, cfg.Exchange, cfg.MarketType, fundingRates)
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, quoteVolume, priceChangePercent float64, tradeCount24h int64) {
		if _, ok := store.Get(symbol); !ok {
			return
		}
		tc := tradeCount24h
		pendingMu.Lock()
		pending[symbol] = &tickerPending{
			volume24hUSDT: quoteVolume,
			change24hPct:  priceChangePercent,
			tradeCount24h: &tc,
		}
		pendingMu.Unlock()
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.BinanceTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewBinanceTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	go handleBinanceChanges(ctx, changes, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	tm := stream.NewBinanceTickerManager(cfg.WsURL, onTicker)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	tm.Run(ctx)
}

func runBybitLinear(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTCUSDT"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		subscribeFunding(nc, cfg.Exchange, cfg.MarketType, fundingRates)
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, turnover24h, price24hPcnt float64) {
		pendingMu.Lock()
		p := pending[symbol]
		if p == nil {
			p = &tickerPending{}
			pending[symbol] = p
		}
		if turnover24h != 0 {
			p.volume24hUSDT = turnover24h
		}
		if price24hPcnt != 0 {
			p.change24hPct = price24hPcnt * 100
		}
		pendingMu.Unlock()
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.BybitTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewBybitTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	tm := stream.NewBybitTickerManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTicker)

	go handleBybitChanges(ctx, changes, tm, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	tm.Run(ctx, symbolNames)
}

func runOkxSwap(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTC-USDT-SWAP"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		subscribeFunding(nc, cfg.Exchange, cfg.MarketType, fundingRates)
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, volume24hUSDT, change24hPct float64) {
		pendingMu.Lock()
		p := pending[symbol]
		if p == nil {
			p = &tickerPending{}
			pending[symbol] = p
		}
		if volume24hUSDT != 0 {
			p.volume24hUSDT = volume24hUSDT
		}
		p.change24hPct = change24hPct
		pendingMu.Unlock()
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.OkxTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewOkxTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, store.Multiplier, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	tm := stream.NewOkxTickerManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTicker)

	go handleOkxChanges(ctx, changes, tm, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	tm.Run(ctx, symbolNames)
}

func newSymbolCalcs() *symbolCalcs {
	return &symbolCalcs{
		natr:        calculator.NewNatrCalculator(15),
		natr1m30:    calculator.NewNatrCalculator(30),
		natr5m14:    calculator.NewNatrCalculator(14),
		correlation: calculator.NewCorrelationCalculator(),
		range5m:     calculator.NewRange5mCalculator(),
	}
}

func fetchCandles(ctx context.Context, candlesAPIURL, exchange, marketType, symbol string, limit int) []candleResponse {
	return fetchCandlesInterval(ctx, candlesAPIURL, exchange, marketType, symbol, "1m", limit)
}

func fetchCandlesInterval(ctx context.Context, candlesAPIURL, exchange, marketType, symbol, interval string, limit int) []candleResponse {
	url := fmt.Sprintf("%s/api/v1/candles/%s/%s/%s?interval=%s&limit=%d", candlesAPIURL, exchange, marketType, symbol, interval, limit)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		slog.Warn("fetch candles: create request failed", "symbol", symbol, "error", err)
		return nil
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		slog.Warn("fetch candles: request failed", "symbol", symbol, "error", err)
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("fetch candles: unexpected status", "symbol", symbol, "status", resp.StatusCode)
		return nil
	}

	var candles []candleResponse
	if err := json.NewDecoder(resp.Body).Decode(&candles); err != nil {
		slog.Warn("fetch candles: decode failed", "symbol", symbol, "error", err)
		return nil
	}
	return candles
}

const bar5mMs = 5 * 60 * 1000

type bar5m struct {
	slot    int64
	high    float64
	low     float64
	close   float64
	started bool
}

func (b *bar5m) add(openTime int64, high, low, closePrice float64) (float64, float64, float64, bool) {
	slot := openTime / bar5mMs
	if !b.started {
		b.slot, b.high, b.low, b.close, b.started = slot, high, low, closePrice, true
		return 0, 0, 0, false
	}
	if slot == b.slot {
		if high > b.high {
			b.high = high
		}
		if low < b.low {
			b.low = low
		}
		b.close = closePrice
		return 0, 0, 0, false
	}
	h, l, c := b.high, b.low, b.close
	b.slot, b.high, b.low, b.close = slot, high, low, closePrice
	return h, l, c, true
}

func warmUp5m(sc *symbolCalcs, candles []candleResponse) {
	for _, c := range candles {
		if h, l, closePrice, closed := sc.bar5m.add(c.OpenTime, c.High, c.Low, c.Close); closed {
			sc.natr5m14.Push(h, l, closePrice)
		}
	}
}

func warmUp(sc *symbolCalcs, candles, refCandles []candleResponse, symbol, referenceSymbol string) {
	for _, c := range candles {
		sc.natr.Push(c.High, c.Low, c.Close)
		sc.natr1m30.Push(c.High, c.Low, c.Close)
		sc.range5m.Push(c.CloseTime, c.High, c.Low, c.Close)
		if symbol != referenceSymbol {
			sc.correlation.PushSymbol(c.CloseTime, c.Close)
		}
	}

	if symbol != referenceSymbol {
		for _, c := range refCandles {
			sc.correlation.PushReference(c.CloseTime, c.Close)
		}
	}
}

func upsertCandleMetrics(candleMetrics *candleMetricsBuffer, symbol string, sc *symbolCalcs) {
	natr := sc.natr.NATR()
	natr1m30 := sc.natr1m30.NATR()
	natr5m14 := sc.natr5m14.NATR()
	correlation := sc.correlation.Compute()
	range5m := sc.range5m.Range()

	if natr == nil && natr1m30 == nil && natr5m14 == nil && correlation == nil && range5m == nil {
		return
	}

	candleMetrics.set(database.CandleMetric{
		Symbol: symbol, NATR: natr, NATR1m30: natr1m30, NATR5m14: natr5m14,
		Correlation: correlation, Range5m: range5m, UpdatedAt: time.Now(),
	})
}

func subscribeCandleClosed(nc *nats.Conn, exchange, marketType string, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, candleMetrics *candleMetricsBuffer, candleSubject, referenceSymbol string, baseAssetOf func(string) string) {
	subject := fmt.Sprintf("candle.closed.%s.%s", exchange, marketType)
	if _, err := nc.Subscribe(subject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		if ev.Interval != "1m" {
			return
		}

		calcsMu.Lock()

		if ev.Symbol == referenceSymbol {
			for sym, sc := range calcs {
				if sym != referenceSymbol {
					sc.correlation.PushReference(ev.CloseTime, ev.Close)
					sc.version++
				}
			}
		}

		sc, ok := calcs[ev.Symbol]
		if !ok {
			calcsMu.Unlock()
			return
		}

		sc.natr.Push(ev.High, ev.Low, ev.Close)
		sc.natr1m30.Push(ev.High, ev.Low, ev.Close)
		if h, l, closePrice, closed := sc.bar5m.add(ev.OpenTime, ev.High, ev.Low, ev.Close); closed {
			sc.natr5m14.Push(h, l, closePrice)
		}
		sc.range5m.Push(ev.CloseTime, ev.High, ev.Low, ev.Close)
		if ev.Symbol != referenceSymbol {
			sc.correlation.PushSymbol(ev.CloseTime, ev.Close)
		}
		sc.version++

		natr := sc.natr.NATR()
		natr1m30 := sc.natr1m30.NATR()
		natr5m14 := sc.natr5m14.NATR()
		var correlation *float64
		if ev.Symbol != referenceSymbol {
			correlation = sc.correlation.Compute()
		}
		range5m := sc.range5m.Range()

		calcsMu.Unlock()

		candleMetrics.set(database.CandleMetric{
			Symbol: ev.Symbol, NATR: natr, NATR1m30: natr1m30, NATR5m14: natr5m14,
			Correlation: correlation, Range5m: range5m, UpdatedAt: time.Now(),
		})

		event := candleMetricsEvent{
			Symbol:      ev.Symbol,
			BaseAsset:   baseAssetOf(ev.Symbol),
			Exchange:    exchange,
			MarketType:  marketType,
			NATR:        natr,
			NATR1m30:    natr1m30,
			NATR5m14:    natr5m14,
			Correlation: correlation,
			Range5m:     range5m,
			UpdatedAt:   time.Now().UnixMilli(),
		}
		data, err := json.Marshal(event)
		if err != nil {
			slog.Error("marshal candle metrics event failed", "error", err)
			return
		}
		if err := nc.Publish(candleSubject, data); err != nil {
			slog.Error("publish candle metrics failed", "subject", candleSubject, "error", err)
		}
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}
}

func startFlushLoop(ctx context.Context, interval time.Duration, mu *sync.Mutex, pending map[string]*tickerPending, repo *database.MetricsRepo, nc *nats.Conn, exchange, marketType, subject string, baseAssetOf func(string) string) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	published := make(map[string]database.TickerMetric)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			mu.Lock()
			rows := make([]database.TickerMetric, 0, len(pending))
			for symbol, p := range pending {
				rows = append(rows, database.TickerMetric{
					Symbol:        symbol,
					Volume24hUSDT: p.volume24hUSDT,
					Change24hPct:  p.change24hPct,
					TradeCount24h: p.tradeCount24h,
				})
			}
			mu.Unlock()

			if err := repo.UpsertTickerMetricsBatch(context.Background(), exchange, marketType, rows); err != nil {
				slog.Error("upsert ticker metrics failed", "symbols", len(rows), "error", err)
				continue
			}

			for _, row := range rows {
				if prev, ok := published[row.Symbol]; ok && tickerMetricEqual(prev, row) {
					continue
				}
				published[row.Symbol] = row
				event := tickerMetricsEvent{
					Symbol:        row.Symbol,
					BaseAsset:     baseAssetOf(row.Symbol),
					Exchange:      exchange,
					MarketType:    marketType,
					Volume24hUSDT: row.Volume24hUSDT,
					Change24hPct:  row.Change24hPct,
					TradeCount24h: row.TradeCount24h,
					UpdatedAt:     time.Now().UnixMilli(),
				}
				data, err := json.Marshal(event)
				if err != nil {
					slog.Error("marshal ticker metrics event failed", "error", err)
					continue
				}
				if err := nc.Publish(subject, data); err != nil {
					slog.Error("publish ticker metrics failed", "subject", subject, "error", err)
				}
			}
		}
	}
}

func tickerMetricEqual(a, b database.TickerMetric) bool {
	if a.Volume24hUSDT != b.Volume24hUSDT || a.Change24hPct != b.Change24hPct {
		return false
	}
	if a.TradeCount24h == nil || b.TradeCount24h == nil {
		return a.TradeCount24h == b.TradeCount24h
	}
	return *a.TradeCount24h == *b.TradeCount24h
}

func handleBinanceChanges(ctx context.Context, changes <-chan symbols.SymbolChange, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.BinanceTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func handleBybitChanges(ctx context.Context, changes <-chan symbols.SymbolChange, tm *stream.BybitTickerManager, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.BybitTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				tm.AddSymbol(ctx, change.Symbol)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				tm.RemoveSymbol(change.Symbol)
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func handleOkxChanges(ctx context.Context, changes <-chan symbols.SymbolChange, tm *stream.OkxTickerManager, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.OkxTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				tm.AddSymbol(ctx, change.Symbol)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				tm.RemoveSymbol(change.Symbol)
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

const (
	candleWarmUpCount = 30
)

func candleFetchLimit(cfg config.Config) int {
	limit := candleWarmUpCount
	if !cfg.WindowEnabled {
		return limit
	}
	seconds, err := window.ParseWindows(cfg.WindowIntervals)
	if err != nil {
		return limit
	}
	for _, ws := range seconds {
		minutes := (ws + 59) / 60
		if minutes > limit {
			limit = minutes
		}
	}
	return limit
}

func newWindowParts(cfg config.Config) (*window.Aggregator, []int) {
	if !cfg.WindowEnabled {
		return nil, nil
	}
	windowSeconds, err := window.ParseWindows(cfg.WindowIntervals)
	if err != nil {
		slog.Error("parse window intervals failed", "value", cfg.WindowIntervals, "error", err)
		os.Exit(1)
	}
	if cfg.WindowBatchSize <= 0 {
		slog.Error("window batch size must be positive", "value", cfg.WindowBatchSize)
		os.Exit(1)
	}
	slog.Info("window engine enabled", "windows", cfg.WindowIntervals)
	return window.NewAggregator(windowSeconds), windowSeconds
}

func extrasLookup(
	pendingMu *sync.Mutex,
	pending map[string]*tickerPending,
	calcsMu *sync.Mutex,
	calcs map[string]*symbolCalcs,
	funding *fundingStore,
	referenceSymbol string,
) func(string) window.SymbolExtras {
	cache := make(map[string]cachedCalcs)

	return func(symbol string) window.SymbolExtras {
		var extras window.SymbolExtras

		pendingMu.Lock()
		if p := pending[symbol]; p != nil {
			if p.volume24hUSDT > 0 {
				v := p.volume24hUSDT
				extras.Volume24hUSDT = &v
			}
			c := p.change24hPct
			extras.Change24hPct = &c
		}
		pendingMu.Unlock()

		calcsMu.Lock()
		sc := calcs[symbol]
		if sc == nil {
			delete(cache, symbol)
		} else {
			entry, ok := cache[symbol]
			if !ok || entry.calcs != sc || entry.version != sc.version {
				entry = cachedCalcs{
					calcs:    sc,
					version:  sc.version,
					natr:     sc.natr.NATR(),
					natr1m30: sc.natr1m30.NATR(),
					natr5m14: sc.natr5m14.NATR(),
				}
				if symbol != referenceSymbol {
					entry.correlation = sc.correlation.Compute()
				}
				cache[symbol] = entry
			}
			extras.NATR = entry.natr
			extras.NATR1m30 = entry.natr1m30
			extras.NATR5m14 = entry.natr5m14
			extras.Correlation = entry.correlation
		}
		calcsMu.Unlock()

		extras.FundingRate = funding.get(symbol)
		return extras
	}
}

type fundingStore struct {
	mu    sync.RWMutex
	rates map[string]float64
}

func newFundingStore() *fundingStore {
	return &fundingStore{rates: make(map[string]float64)}
}

func (f *fundingStore) set(symbol string, rate float64) {
	f.mu.Lock()
	f.rates[symbol] = rate
	f.mu.Unlock()
}

func (f *fundingStore) get(symbol string) *float64 {
	f.mu.RLock()
	defer f.mu.RUnlock()
	rate, ok := f.rates[symbol]
	if !ok {
		return nil
	}
	return &rate
}

func subscribeFunding(nc *nats.Conn, exchange, marketType string, store *fundingStore) {
	subject := fmt.Sprintf("funding.updated.%s.%s", exchange, marketType)
	if _, err := nc.Subscribe(subject, func(msg *nats.Msg) {
		var ev struct {
			Symbol string  `json:"symbol"`
			Rate   float64 `json:"rate"`
		}
		if err := json.Unmarshal(msg.Data, &ev); err != nil || ev.Symbol == "" {
			return
		}
		store.set(ev.Symbol, ev.Rate*100)
	}); err != nil {
		slog.Error("subscribe funding failed", "subject", subject, "error", err)
		return
	}
	slog.Info("funding subscribed", "subject", subject)
}

func restoreMinutes(ctx context.Context, agg *window.Aggregator, repo *database.WindowMinutesRepo, minuteSlots int) {
	if agg == nil || repo == nil {
		return
	}
	minMinute := time.Now().Unix()/60 - int64(minuteSlots)
	rows, err := repo.LoadSince(ctx, minMinute)
	if err != nil {
		slog.Error("restore window minutes failed", "error", err)
		return
	}
	for _, m := range rows {
		agg.RestoreMinute(m.Symbol, m.Minute, window.MinuteFlow{
			VolumeUSD:  m.VolumeUSD,
			BuyUSD:     m.BuyUSD,
			SellUSD:    m.SellUSD,
			TradeCount: m.TradeCount,
			Open:       m.Open,
			High:       m.High,
			Low:        m.Low,
			Close:      m.Close,
			HasFlow:    true,
		}, m.MaxTradeUSD, m.MaxIsBuy)
	}
	slog.Info("window minutes restored", "rows", len(rows))
}

func startMinutePersist(ctx context.Context, agg *window.Aggregator, repo *database.WindowMinutesRepo, minuteSlots int) {
	if agg == nil || repo == nil {
		return
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	pruneAt := time.Now().Add(time.Hour)

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			closed := agg.ClosedMinutes(now.Unix()/60 - 1)
			if len(closed) > 0 {
				rows := make([]database.WindowMinute, 0, len(closed))
				for _, c := range closed {
					rows = append(rows, database.WindowMinute{
						Symbol: c.Symbol, Minute: c.Minute, VolumeUSD: c.VolumeUSD,
						BuyUSD: c.BuyUSD, SellUSD: c.SellUSD, TradeCount: c.TradeCount,
						MaxTradeUSD: c.MaxTradeUSD, MaxIsBuy: c.MaxIsBuy,
						Open: c.Open, High: c.High, Low: c.Low, Close: c.Close,
					})
				}
				saveCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				if err := repo.Save(saveCtx, rows); err != nil {
					slog.Error("save window minutes failed", "error", err)
				}
				cancel()
			}

			if now.After(pruneAt) {
				pruneAt = now.Add(time.Hour)
				pruneCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				deleted, err := repo.Prune(pruneCtx, now.Unix()/60-int64(minuteSlots))
				cancel()
				if err != nil {
					slog.Error("prune window minutes failed", "error", err)
				} else if deleted > 0 {
					slog.Info("window minutes pruned", "deleted", deleted)
				}
			}
		}
	}
}

func warmMinutes(agg *window.Aggregator, symbol string, candles []candleResponse) {
	if agg == nil {
		return
	}
	for _, c := range candles {
		flow := window.MinuteFlow{
			VolumeUSD: c.VolumeUSDT,
			Open:      c.Open,
			High:      c.High,
			Low:       c.Low,
			Close:     c.Close,
		}
		if c.TradeCount != nil && c.TakerBuyVolumeUSDT != nil {
			flow.TradeCount = *c.TradeCount
			flow.BuyUSD = *c.TakerBuyVolumeUSDT
			flow.SellUSD = c.VolumeUSDT - *c.TakerBuyVolumeUSDT
			if flow.SellUSD < 0 {
				flow.SellUSD = 0
			}
			flow.HasFlow = true
		}
		agg.WarmMinute(symbol, c.OpenTime/1000/60, flow)
	}
}

func forgetWindow(agg *window.Aggregator, symbol string) {
	if agg != nil {
		agg.Remove(symbol)
	}
}

func runBinanceSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTCUSDT"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, quoteVolume, priceChangePercent float64, tradeCount24h int64) {
		if _, ok := store.Get(symbol); !ok {
			return
		}
		tc := tradeCount24h
		pendingMu.Lock()
		pending[symbol] = &tickerPending{
			volume24hUSDT: quoteVolume,
			change24hPct:  priceChangePercent,
			tradeCount24h: &tc,
		}
		pendingMu.Unlock()
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	tm := stream.NewBinanceSpotTickerManager(cfg.WsURL, onTicker)
	go tm.Run(ctx, symbolNames)

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.BinanceSpotTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewBinanceSpotTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	go handleBinanceSpotChanges(ctx, changes, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	<-ctx.Done()
}

func handleBinanceSpotChanges(ctx context.Context, changes <-chan symbols.SymbolChange, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.BinanceSpotTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func runBybitSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTCUSDT"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, turnover24h, price24hPcnt float64) {
		pendingMu.Lock()
		p := pending[symbol]
		if p == nil {
			p = &tickerPending{}
			pending[symbol] = p
		}
		if turnover24h != 0 {
			p.volume24hUSDT = turnover24h
		}
		if price24hPcnt != 0 {
			p.change24hPct = price24hPcnt * 100
		}
		pendingMu.Unlock()
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.BybitSpotTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewBybitSpotTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	tm := stream.NewBybitSpotTickerManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTicker)

	go handleBybitSpotChanges(ctx, changes, tm, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	tm.Run(ctx, symbolNames)
}

func handleBybitSpotChanges(ctx context.Context, changes <-chan symbols.SymbolChange, tm *stream.BybitSpotTickerManager, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.BybitSpotTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				tm.AddSymbol(ctx, change.Symbol)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				tm.RemoveSymbol(change.Symbol)
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func runOkxSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTC-USDT"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, volume24hUSDT, change24hPct float64) {
		pendingMu.Lock()
		p := pending[symbol]
		if p == nil {
			p = &tickerPending{}
			pending[symbol] = p
		}
		if volume24hUSDT != 0 {
			p.volume24hUSDT = volume24hUSDT
		}
		p.change24hPct = change24hPct
		pendingMu.Unlock()
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.OkxSpotTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewOkxSpotTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	tm := stream.NewOkxSpotTickerManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTicker)

	go handleOkxSpotChanges(ctx, changes, tm, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	tm.Run(ctx, symbolNames)
}

func handleOkxSpotChanges(ctx context.Context, changes <-chan symbols.SymbolChange, tm *stream.OkxSpotTickerManager, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.OkxSpotTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				tm.AddSymbol(ctx, change.Symbol)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				tm.RemoveSymbol(change.Symbol)
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func runGateSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTC_USDT"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, turnover24h, price24hPcnt float64) {
		pendingMu.Lock()
		p := pending[symbol]
		if p == nil {
			p = &tickerPending{}
			pending[symbol] = p
		}
		if turnover24h != 0 {
			p.volume24hUSDT = turnover24h
		}
		if price24hPcnt != 0 {
			p.change24hPct = price24hPcnt
		}
		pendingMu.Unlock()
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.GateSpotTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewGateSpotTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	tm := stream.NewGateSpotTickerManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTicker)

	go handleGateSpotChanges(ctx, changes, tm, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	tm.Run(ctx, symbolNames)
}

func handleGateSpotChanges(ctx context.Context, changes <-chan symbols.SymbolChange, tm *stream.GateSpotTickerManager, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.GateSpotTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				tm.AddSymbol(ctx, change.Symbol)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				tm.RemoveSymbol(change.Symbol)
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func runGateFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTC_USDT"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		subscribeFunding(nc, cfg.Exchange, cfg.MarketType, fundingRates)
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, volume24hUSDT, change24hPct float64) {
		pendingMu.Lock()
		p := pending[symbol]
		if p == nil {
			p = &tickerPending{}
			pending[symbol] = p
		}
		if volume24hUSDT != 0 {
			p.volume24hUSDT = volume24hUSDT
		}
		p.change24hPct = change24hPct
		pendingMu.Unlock()
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.GateFuturesTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewGateFuturesTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, store.Multiplier, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	tm := stream.NewGateFuturesTickerManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTicker)

	go handleGateFuturesChanges(ctx, changes, tm, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	tm.Run(ctx, symbolNames)
}

func handleGateFuturesChanges(ctx context.Context, changes <-chan symbols.SymbolChange, tm *stream.GateFuturesTickerManager, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.GateFuturesTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				tm.AddSymbol(ctx, change.Symbol)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				tm.RemoveSymbol(change.Symbol)
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func runAsterFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTCUSDT"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		subscribeFunding(nc, cfg.Exchange, cfg.MarketType, fundingRates)
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, volume24hUSDT, change24hPct float64) {
		pendingMu.Lock()
		p := pending[symbol]
		if p == nil {
			p = &tickerPending{}
			pending[symbol] = p
		}
		if volume24hUSDT != 0 {
			p.volume24hUSDT = volume24hUSDT
		}
		p.change24hPct = change24hPct
		pendingMu.Unlock()
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.AsterFuturesTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewAsterFuturesTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	tm := stream.NewAsterFuturesTickerManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTicker)

	go handleAsterFuturesChanges(ctx, changes, tm, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	tm.Run(ctx, symbolNames)
}

func handleAsterFuturesChanges(ctx context.Context, changes <-chan symbols.SymbolChange, tm *stream.AsterFuturesTickerManager, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.AsterFuturesTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				tm.AddSymbol(ctx, change.Symbol)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				tm.RemoveSymbol(change.Symbol)
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func runAsterSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTCUSDT"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, turnover24h, price24hPcnt float64) {
		pendingMu.Lock()
		p := pending[symbol]
		if p == nil {
			p = &tickerPending{}
			pending[symbol] = p
		}
		if turnover24h != 0 {
			p.volume24hUSDT = turnover24h
		}
		if price24hPcnt != 0 {
			p.change24hPct = price24hPcnt
		}
		pendingMu.Unlock()
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.AsterSpotTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewAsterSpotTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	tm := stream.NewAsterSpotTickerManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTicker)

	go handleAsterSpotChanges(ctx, changes, tm, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	tm.Run(ctx, symbolNames)
}

func handleAsterSpotChanges(ctx context.Context, changes <-chan symbols.SymbolChange, tm *stream.AsterSpotTickerManager, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.AsterSpotTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				tm.AddSymbol(ctx, change.Symbol)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				tm.RemoveSymbol(change.Symbol)
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func subscribeWindowDemand(nc *nats.Conn, cfg config.Config, aggregator *window.Aggregator) {
	market := cfg.Exchange + ":" + cfg.MarketType
	if _, err := nc.Subscribe(window.SubjectWindowDemand, func(msg *nats.Msg) {
		var payload struct {
			Markets map[string][]string `json:"markets"`
		}
		if err := json.Unmarshal(msg.Data, &payload); err != nil {
			slog.Warn("window demand: unmarshal failed", "error", err)
			return
		}
		requested := payload.Markets[market]
		seconds := make([]int, 0, len(requested))
		for _, raw := range requested {
			value, err := window.ParseWindow(raw)
			if err != nil {
				slog.Warn("window demand: unknown window", "window", raw)
				continue
			}
			seconds = append(seconds, value)
		}
		aggregator.SetEnabledWindows(seconds)
	}); err != nil {
		slog.Error("window demand: subscribe failed", "error", err)
	}
}

func runBitgetFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTCUSDT"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		subscribeFunding(nc, cfg.Exchange, cfg.MarketType, fundingRates)
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, volume24hUSDT, change24h float64) {
		pendingMu.Lock()
		p := pending[symbol]
		if p == nil {
			p = &tickerPending{}
			pending[symbol] = p
		}
		if volume24hUSDT != 0 {
			p.volume24hUSDT = volume24hUSDT
		}
		p.change24hPct = change24h * 100
		pendingMu.Unlock()
	}
	isTrading := func(symbol string) bool {
		sym, ok := store.Get(symbol)
		return ok && sym.Status == "TRADING"
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.BitgetFuturesTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewBitgetFuturesTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	poller := stream.NewBitgetFuturesTickerPoller(cfg.BaseURL, cfg.TickerPollInterval, isTrading, onTicker)

	go handleBitgetFuturesChanges(ctx, changes, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	poller.Run(ctx)
}

func handleBitgetFuturesChanges(ctx context.Context, changes <-chan symbols.SymbolChange, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.BitgetFuturesTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func runBitgetSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTCUSDT"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		subscribeFunding(nc, cfg.Exchange, cfg.MarketType, fundingRates)
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, volume24hUSDT, change24h float64) {
		pendingMu.Lock()
		p := pending[symbol]
		if p == nil {
			p = &tickerPending{}
			pending[symbol] = p
		}
		if volume24hUSDT != 0 {
			p.volume24hUSDT = volume24hUSDT
		}
		p.change24hPct = change24h * 100
		pendingMu.Unlock()
	}
	isTrading := func(symbol string) bool {
		sym, ok := store.Get(symbol)
		return ok && sym.Status == "TRADING"
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.BitgetSpotTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewBitgetSpotTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	poller := stream.NewBitgetSpotTickerPoller(cfg.BaseURL, cfg.TickerPollInterval, isTrading, onTicker)

	go handleBitgetSpotChanges(ctx, changes, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	poller.Run(ctx)
}

func handleBitgetSpotChanges(ctx context.Context, changes <-chan symbols.SymbolChange, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.BitgetSpotTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func runHyperliquidFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTC"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		subscribeFunding(nc, cfg.Exchange, cfg.MarketType, fundingRates)
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, volume24hUSDT, change24h float64) {
		pendingMu.Lock()
		p := pending[symbol]
		if p == nil {
			p = &tickerPending{}
			pending[symbol] = p
		}
		if volume24hUSDT != 0 {
			p.volume24hUSDT = volume24hUSDT
		}
		p.change24hPct = change24h * 100
		pendingMu.Unlock()
	}
	isTrading := func(symbol string) bool {
		sym, ok := store.Get(symbol)
		return ok && sym.Status == "TRADING"
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.HyperliquidFuturesTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewHyperliquidFuturesTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	poller := stream.NewHyperliquidFuturesTickerPoller(cfg.BaseURL, cfg.TickerPollInterval, isTrading, onTicker)

	go handleHyperliquidFuturesChanges(ctx, changes, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	poller.Run(ctx)
}

func handleHyperliquidFuturesChanges(ctx context.Context, changes <-chan symbols.SymbolChange, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.HyperliquidFuturesTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func runKucoinFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTCUSDT"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		subscribeFunding(nc, cfg.Exchange, cfg.MarketType, fundingRates)
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, volume24hUSDT, change24h float64) {
		pendingMu.Lock()
		p := pending[symbol]
		if p == nil {
			p = &tickerPending{}
			pending[symbol] = p
		}
		if volume24hUSDT != 0 {
			p.volume24hUSDT = volume24hUSDT
		}
		p.change24hPct = change24h * 100
		pendingMu.Unlock()
	}
	isTrading := func(symbol string) bool {
		sym, ok := store.Get(symbol)
		return ok && sym.Status == "TRADING"
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.KucoinFuturesTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewKucoinFuturesTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, store.Multiplier, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	poller := stream.NewKucoinFuturesTickerPoller(cfg.BaseURL, cfg.TickerPollInterval, isTrading, onTicker)

	go handleKucoinFuturesChanges(ctx, changes, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	poller.Run(ctx)
}

func handleKucoinFuturesChanges(ctx context.Context, changes <-chan symbols.SymbolChange, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.KucoinFuturesTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func runKucoinSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.MetricsRepo, candleMetrics *candleMetricsBuffer, pool *pgxpool.Pool, ready *atomic.Bool) {
	const referenceSymbol = "BTCUSDT"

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

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	calcs := make(map[string]*symbolCalcs)
	var calcsMu sync.Mutex

	windowAggregator, windowSeconds := newWindowParts(cfg)
	fundingRates := newFundingStore()
	var minutesRepo *database.WindowMinutesRepo
	if cfg.WindowEnabled {
		subscribeFunding(nc, cfg.Exchange, cfg.MarketType, fundingRates)
		minutesRepo = database.NewWindowMinutesRepo(pool, cfg.Exchange, cfg.MarketType)
		restoreMinutes(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
		go startMinutePersist(ctx, windowAggregator, minutesRepo, windowAggregator.MinuteSlots())
	}

	refCandles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, referenceSymbol, candleFetchLimit(cfg))
	slog.Info("cold start: loaded reference candles", "symbol", referenceSymbol, "count", len(refCandles))

	forEachColdStartCandles(ctx, cfg, symbolNames, candleFetchLimit(cfg), func(sym string, candles []candleResponse) {
		sc := newSymbolCalcs()
		warmUp(sc, candles, refCandles, sym, referenceSymbol)
		warmUp5m(sc, candles)
		warmMinutes(windowAggregator, sym, candles)
		calcs[sym] = sc

		upsertCandleMetrics(candleMetrics, sym, sc)
	})
	slog.Info("cold start complete", "symbols", len(symbolNames))

	var pendingMu sync.Mutex
	pending := make(map[string]*tickerPending)

	onTicker := func(symbol string, volume24hUSDT, change24h float64) {
		pendingMu.Lock()
		p := pending[symbol]
		if p == nil {
			p = &tickerPending{}
			pending[symbol] = p
		}
		if volume24hUSDT != 0 {
			p.volume24hUSDT = volume24hUSDT
		}
		p.change24hPct = change24h * 100
		pendingMu.Unlock()
	}
	isTrading := func(symbol string) bool {
		sym, ok := store.Get(symbol)
		return ok && sym.Status == "TRADING"
	}

	tickerSubject := fmt.Sprintf("metrics.ticker.%s.%s", cfg.Exchange, cfg.MarketType)
	candleSubject := fmt.Sprintf("metrics.candle.%s.%s", cfg.Exchange, cfg.MarketType)

	go startFlushLoop(ctx, cfg.FlushInterval, &pendingMu, pending, repo, nc, cfg.Exchange, cfg.MarketType, tickerSubject, store.BaseAsset)

	subscribeCandleClosed(nc, cfg.Exchange, cfg.MarketType, &calcsMu, calcs, candleMetrics, candleSubject, referenceSymbol, store.BaseAsset)

	var tradeManager *trades.KucoinSpotTradeManager
	if cfg.WindowEnabled {
		tradeManager = trades.NewKucoinSpotTradeManager(cfg.WindowTradeWsURL, cfg.SymbolsPerConnection, windowAggregator.AddTrade)
		subscribeWindowDemand(nc, cfg, windowAggregator)
		publisher := window.NewPublisher(nc, cfg.Exchange, cfg.MarketType, windowAggregator, windowSeconds,
			store.BaseAsset, extrasLookup(&pendingMu, pending, &calcsMu, calcs, fundingRates, referenceSymbol), cfg.WindowBatchSize)
		go tradeManager.Run(ctx, symbolNames)
		go publisher.Run(ctx, cfg.WindowPublishInterval)
	}

	poller := stream.NewKucoinSpotTickerPoller(cfg.BaseURL, cfg.TickerPollInterval, isTrading, onTicker)

	go handleKucoinSpotChanges(ctx, changes, cfg, &calcsMu, calcs, refCandles, candleMetrics, referenceSymbol, tradeManager, windowAggregator)

	ready.Store(true)
	slog.Info("metrics started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	poller.Run(ctx)
}

func handleKucoinSpotChanges(ctx context.Context, changes <-chan symbols.SymbolChange, cfg config.Config, calcsMu *sync.Mutex, calcs map[string]*symbolCalcs, refCandles []candleResponse, candleMetrics *candleMetricsBuffer, referenceSymbol string, tradeManager *trades.KucoinSpotTradeManager, agg *window.Aggregator) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sc := newSymbolCalcs()
				candles := fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, change.Symbol, candleFetchLimit(cfg))
				warmUp(sc, candles, refCandles, change.Symbol, referenceSymbol)
				warmUp5m(sc, candles)
				warmMinutes(agg, change.Symbol, candles)

				calcsMu.Lock()
				calcs[change.Symbol] = sc
				calcsMu.Unlock()

				upsertCandleMetrics(candleMetrics, change.Symbol, sc)
				if tradeManager != nil {
					tradeManager.AddSymbol(ctx, change.Symbol)
				}
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				calcsMu.Lock()
				delete(calcs, change.Symbol)
				calcsMu.Unlock()
				if tradeManager != nil {
					tradeManager.RemoveSymbol(change.Symbol)
				}
				forgetWindow(agg, change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}
