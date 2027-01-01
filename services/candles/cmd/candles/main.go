package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	asterfutures "warden/exchange-clients/aster/futures"
	asterspot "warden/exchange-clients/aster/spot"
	binancespot "warden/exchange-clients/binance/spot"
	bitgetfutures "warden/exchange-clients/bitget/futures"
	bitgetspot "warden/exchange-clients/bitget/spot"
	bybitspot "warden/exchange-clients/bybit/spot"
	exchConfig "warden/exchange-clients/config"
	gatefutures "warden/exchange-clients/gate/futures"
	gatespot "warden/exchange-clients/gate/spot"
	hlfutures "warden/exchange-clients/hyperliquid/futures"
	kucoinfutures "warden/exchange-clients/kucoin/futures"
	kucoinspot "warden/exchange-clients/kucoin/spot"
	okxspot "warden/exchange-clients/okx/spot"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"warden/exchange-clients/binance/futures"
	"warden/exchange-clients/bybit/linear"
	okxswap "warden/exchange-clients/okx/swap"
	"warden/internal/liveproxy"
	"warden/services/candles/internal/backfill"
	"warden/services/candles/internal/binance"
	"warden/services/candles/internal/config"
	"warden/services/candles/internal/database"
	"warden/services/candles/internal/stream"
	"warden/services/candles/internal/symbols"
)

type candleEvent struct {
	Symbol     string   `json:"symbol"`
	Interval   string   `json:"interval"`
	OpenTime   int64    `json:"open_time"`
	CloseTime  int64    `json:"close_time"`
	Open       float64  `json:"open"`
	High       float64  `json:"high"`
	Low        float64  `json:"low"`
	Close      float64  `json:"close"`
	VolumeUSDT float64  `json:"volume_usdt"`
	TradeCount *int64   `json:"trade_count,omitempty"`
	TakerBuy   *float64 `json:"taker_buy_volume_usdt,omitempty"`
}

type intervalBackfiller interface {
	BackfillAll(ctx context.Context, symbols []string)
	BackfillSymbol(ctx context.Context, symbol string) error
	BackfillGap(ctx context.Context, symbol string, gap backfill.Gap) error
	IsBackfilling(symbol string) bool
}

type intervalStore struct {
	interval   string
	intervalMs int64
	windowSize int
	rollupFrom string
	repo       *database.CandlesRepo
	backfill   intervalBackfiller

	lastOpenTimesMu sync.Mutex
	lastOpenTimes   map[string]int64

	trimIntervalMs int64
	lastTrimMu     sync.Mutex
	lastTrim       map[string]int64
}

func (s *intervalStore) trimDue(symbols []string) []string {
	now := time.Now().UnixMilli()
	s.lastTrimMu.Lock()
	defer s.lastTrimMu.Unlock()
	if s.lastTrim == nil {
		s.lastTrim = make(map[string]int64)
	}
	due := make([]string, 0, len(symbols))
	for _, symbol := range symbols {
		last, ok := s.lastTrim[symbol]
		if !ok {
			last = now - rand.Int64N(s.trimIntervalMs)
			s.lastTrim[symbol] = last
		}
		if now-last < s.trimIntervalMs {
			continue
		}
		s.lastTrim[symbol] = now
		due = append(due, symbol)
	}
	return due
}

func (s *intervalStore) lastOpenTime(symbol string) (int64, bool) {
	s.lastOpenTimesMu.Lock()
	defer s.lastOpenTimesMu.Unlock()
	openTime, ok := s.lastOpenTimes[symbol]
	return openTime, ok
}

func (s *intervalStore) setLastOpenTime(symbol string, openTime int64) {
	s.lastOpenTimesMu.Lock()
	defer s.lastOpenTimesMu.Unlock()
	if s.lastOpenTimes == nil {
		s.lastOpenTimes = make(map[string]int64)
	}
	s.lastOpenTimes[symbol] = openTime
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	cfg, err := config.FromEnv()
	if err != nil {
		slog.Error("config load failed", "error", err)
		os.Exit(1)
	}

	wsIntervals, err := cfg.ParsedWsIntervals()
	if err != nil {
		slog.Error("parse ws intervals failed", "error", err)
		os.Exit(1)
	}
	storeIntervals, err := cfg.ParsedStoreIntervals()
	if err != nil {
		slog.Error("parse store intervals failed", "error", err)
		os.Exit(1)
	}
	for _, si := range storeIntervals {
		slog.Info("store interval configured", "interval", si.Interval, "window", si.WindowSize, "source", intervalSource(si))
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, backfillPool, err := connectCandlePools(ctx, cfg.DatabaseURL, cfg.CandleWriteWorkers)
	if err != nil {
		slog.Error("database connect failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	defer backfillPool.Close()
	slog.Info("database pools configured", "write_connections", pool.Config().MaxConns, "backfill_connections", backfillPool.Config().MaxConns)

	nc, err := nats.Connect(cfg.NatsURL)
	if err != nil {
		slog.Error("nats connect failed", "error", err)
		os.Exit(1)
	}
	defer nc.Close()

	natsSubject := fmt.Sprintf("candle.closed.%s.%s", cfg.Exchange, cfg.MarketType)

	var ready atomic.Bool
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

	cfg.BackfillProxies = liveproxy.Filter(ctx, cfg.BackfillProxies, cfg.BaseURL, time.Duration(cfg.BackfillHTTPTimeoutSec)*time.Second)

	key := cfg.Exchange + ":" + cfg.MarketType
	switch key {
	case "binance:futures":
		runBinanceFutures(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	case "binance:spot":
		runBinanceSpot(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	case "bybit:linear":
		runBybitLinear(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	case "gate:futures":
		runGateFutures(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	case "gate:spot":
		runGateSpot(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	case "bybit:spot":
		runBybitSpot(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	case "okx:swap":
		runOkxSwap(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	case "okx:spot":
		runOkxSpot(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	case "aster:futures":
		runAsterFutures(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	case "aster:spot":
		runAsterSpot(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	case "bitget:futures":
		runBitgetFutures(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	case "bitget:spot":
		runBitgetSpot(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	case "hyperliquid:futures":
		runHyperliquidFutures(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	case "kucoin:futures":
		runKucoinFutures(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	case "kucoin:spot":
		runKucoinSpot(ctx, cfg, nc, pool, backfillPool, wsIntervals, storeIntervals, natsSubject, &ready)
	default:
		slog.Error("unsupported exchange/market", "key", key)
		os.Exit(1)
	}
}

func intervalSource(si config.StoreInterval) string {
	if si.RollupFrom == "" {
		return "ws"
	}
	return "rollup from " + si.RollupFrom
}

func runBinanceFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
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

	proxyClient, err := newProxyClient(cfg)
	if err != nil {
		slog.Error("proxy client init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("backfill proxy pool ready", "size", proxyClient.PoolSize())

	stores := make([]*intervalStore, 0, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       backfill.NewBinanceBackfill(proxyClient, cfg.BaseURL, backfillConfig(cfg), repo, si.WindowSize, si.Interval, si.IntervalMs),
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update futures.KlineUpdate) error {
		tradeCount := update.Kline.TradeCount
		takerBuy := update.Kline.TakerBuyQuoteVolume
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:             update.Symbol,
			OpenTime:           update.Kline.OpenTime,
			CloseTime:          update.Kline.CloseTime,
			Open:               update.Kline.Open,
			High:               update.Kline.High,
			Low:                update.Kline.Low,
			Close:              update.Kline.Close,
			VolumeUSDT:         update.Kline.QuoteVolume,
			TradeCount:         &tradeCount,
			TakerBuyVolumeUSDT: &takerBuy,
		})
	}

	sm := stream.NewBinanceStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle)

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runBybitLinear(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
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

	proxyClient, err := newProxyClient(cfg)
	if err != nil {
		slog.Error("proxy client init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("backfill proxy pool ready", "size", proxyClient.PoolSize())

	stores := make([]*intervalStore, 0, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       backfill.NewBybitBackfill(proxyClient, cfg.BaseURL, backfillConfig(cfg), repo, si.WindowSize, si.Interval, si.IntervalMs),
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update linear.KlineUpdate) error {
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:     update.Symbol,
			OpenTime:   update.Kline.OpenTime,
			CloseTime:  update.Kline.CloseTime,
			Open:       update.Kline.Open,
			High:       update.Kline.High,
			Low:        update.Kline.Low,
			Close:      update.Kline.Close,
			VolumeUSDT: update.Kline.QuoteVolume,
		})
	}

	sm := stream.NewBybitStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle)

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runOkxSwap(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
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

	proxyClient, err := newProxyClient(cfg)
	if err != nil {
		slog.Error("proxy client init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("backfill proxy pool ready", "size", proxyClient.PoolSize())

	stores := make([]*intervalStore, 0, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       backfill.NewOkxBackfill(proxyClient, cfg.BaseURL, backfillConfig(cfg), repo, si.WindowSize, si.Interval, si.IntervalMs),
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update okxswap.KlineUpdate) error {
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:     update.Symbol,
			OpenTime:   update.Kline.OpenTime,
			CloseTime:  update.Kline.CloseTime,
			Open:       update.Kline.Open,
			High:       update.Kline.High,
			Low:        update.Kline.Low,
			Close:      update.Kline.Close,
			VolumeUSDT: update.Kline.QuoteVolume,
		})
	}

	sm := stream.NewOkxStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle)

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func handleClosedCandles(stores []*intervalStore, nc *nats.Conn, natsSubject string, jobs []candleWriteJob) {
	ctx := context.Background()

	byInterval := make(map[string][]database.Candle, len(jobs))
	for _, job := range jobs {
		byInterval[job.interval] = append(byInterval[job.interval], job.candle)
	}

	for interval, candles := range byInterval {
		for _, s := range stores {
			if s.interval != interval || s.rollupFrom != "" {
				continue
			}
			persistCandles(ctx, s, candles)
			break
		}
	}

	publishClosedCandles(ctx, stores, nc, natsSubject, jobs)
}

func publishClosedCandles(ctx context.Context, stores []*intervalStore, nc *nats.Conn, natsSubject string, jobs []candleWriteJob) {
	for _, job := range jobs {
		publishCandle(nc, natsSubject, toEvent(job.interval, job.candle))
	}

	for _, target := range stores {
		if target.rollupFrom == "" {
			continue
		}
		var sources []database.Candle
		for _, job := range jobs {
			if job.interval == target.rollupFrom {
				sources = append(sources, job.candle)
			}
		}
		if len(sources) > 0 {
			rollupBatch(ctx, stores, target, nc, natsSubject, sources)
		}
	}
}

func persistCandles(ctx context.Context, s *intervalStore, candles []database.Candle) {
	if len(candles) == 0 {
		return
	}

	symbols := make([]string, 0, len(candles))
	latestOpenTimes := make(map[string]int64, len(candles))
	for _, candle := range candles {
		last, ok := latestOpenTimes[candle.Symbol]
		if !ok {
			symbols = append(symbols, candle.Symbol)
		}
		if !ok || candle.OpenTime > last {
			latestOpenTimes[candle.Symbol] = candle.OpenTime
		}
	}

	unknown := make([]string, 0, len(symbols))
	for _, symbol := range symbols {
		if _, ok := s.lastOpenTime(symbol); !ok {
			unknown = append(unknown, symbol)
		}
	}
	if len(unknown) > 0 {
		stored, err := s.repo.GetLastOpenTimes(ctx, unknown)
		if err != nil {
			slog.Error("get last open times failed", "interval", s.interval, "count", len(unknown), "error", err)
		}
		for symbol, openTime := range stored {
			s.setLastOpenTime(symbol, openTime)
		}
	}

	ordered := slices.Clone(candles)
	slices.SortFunc(ordered, func(a, b database.Candle) int {
		if c := strings.Compare(a.Symbol, b.Symbol); c != 0 {
			return c
		}
		return cmp.Compare(a.OpenTime, b.OpenTime)
	})
	seen := make(map[string]int64, len(symbols))
	for _, candle := range ordered {
		lastOpenTime, exists := seen[candle.Symbol]
		if !exists {
			lastOpenTime, exists = s.lastOpenTime(candle.Symbol)
		}
		if exists && candle.OpenTime < lastOpenTime {
			continue
		}
		seen[candle.Symbol] = candle.OpenTime
		if !exists || candle.OpenTime <= lastOpenTime+s.intervalMs {
			continue
		}
		slog.Warn("gap detected, triggering backfill", "symbol", candle.Symbol, "interval", s.interval, "last", lastOpenTime, "current", candle.OpenTime)
		symbol := candle.Symbol
		gap := backfill.Gap{After: lastOpenTime, Before: candle.OpenTime}
		go func() {
			if err := s.backfill.BackfillGap(context.Background(), symbol, gap); err != nil {
				slog.Error("gap backfill failed", "symbol", symbol, "interval", s.interval, "error", err)
			}
		}()
	}

	if err := s.repo.Upsert(ctx, candles); err != nil {
		slog.Error("upsert candles failed", "interval", s.interval, "count", len(candles), "error", err)
	}

	for _, symbol := range symbols {
		s.setLastOpenTime(symbol, latestOpenTimes[symbol])
	}

	trimSymbols := make([]string, 0, len(symbols))
	for _, symbol := range symbols {
		if !s.backfill.IsBackfilling(symbol) {
			trimSymbols = append(trimSymbols, symbol)
		}
	}
	trimSymbols = s.trimDue(trimSymbols)
	trimCutoffs := make([]int64, 0, len(trimSymbols))
	for _, symbol := range trimSymbols {
		trimCutoffs = append(trimCutoffs, latestOpenTimes[symbol]-int64(s.windowSize-1)*s.intervalMs)
	}
	if err := s.repo.TrimBeforeBatch(ctx, trimSymbols, trimCutoffs); err != nil {
		slog.Error("trim candles failed", "interval", s.interval, "count", len(trimSymbols), "error", err)
	}
}

func rollupBatch(ctx context.Context, stores []*intervalStore, target *intervalStore, nc *nats.Conn, natsSubject string, sources []database.Candle) {
	sourceStore := findStore(stores, target.rollupFrom)
	if sourceStore == nil {
		return
	}

	buckets := make(map[int64][]string)
	for _, source := range sources {
		bucketStart := source.OpenTime - source.OpenTime%target.intervalMs
		if source.OpenTime+sourceStore.intervalMs != bucketStart+target.intervalMs {
			continue
		}
		if !slices.Contains(buckets[bucketStart], source.Symbol) {
			buckets[bucketStart] = append(buckets[bucketStart], source.Symbol)
		}
	}

	expected := int(target.intervalMs / sourceStore.intervalMs)
	for bucketStart, symbols := range buckets {
		partsBySymbol, err := sourceStore.repo.GetRangeBySymbols(ctx, symbols, bucketStart, bucketStart+target.intervalMs)
		if err != nil {
			slog.Error("rollup read source failed", "symbols", len(symbols), "interval", target.interval, "error", err)
			continue
		}

		candles := make([]database.Candle, 0, len(symbols))
		for _, symbol := range symbols {
			parts := partsBySymbol[symbol]
			if len(parts) < expected {
				slog.Warn("rollup source incomplete, falling back to backfill", "symbol", symbol, "interval", target.interval, "have", len(parts), "want", expected)
				go func() {
					if err := target.backfill.BackfillSymbol(context.Background(), symbol); err != nil {
						slog.Error("rollup backfill failed", "symbol", symbol, "interval", target.interval, "error", err)
					}
				}()
				continue
			}
			candle := database.Candle{
				Symbol:    symbol,
				OpenTime:  bucketStart,
				CloseTime: bucketStart + target.intervalMs - 1,
				Open:      parts[0].Open,
				High:      parts[0].High,
				Low:       parts[0].Low,
				Close:     parts[len(parts)-1].Close,
			}
			for _, p := range parts {
				if p.High > candle.High {
					candle.High = p.High
				}
				if p.Low < candle.Low {
					candle.Low = p.Low
				}
				candle.VolumeUSDT += p.VolumeUSDT
			}
			candles = append(candles, candle)
		}
		if len(candles) == 0 {
			continue
		}

		if err := target.repo.Upsert(ctx, candles); err != nil {
			slog.Error("rollup upsert failed", "symbols", len(candles), "interval", target.interval, "error", err)
			continue
		}

		trimSymbols := make([]string, 0, len(candles))
		openTimes := make(map[string]int64, len(candles))
		for _, candle := range candles {
			if !target.backfill.IsBackfilling(candle.Symbol) {
				trimSymbols = append(trimSymbols, candle.Symbol)
				openTimes[candle.Symbol] = candle.OpenTime
			}
		}
		trimSymbols = target.trimDue(trimSymbols)
		trimCutoffs := make([]int64, 0, len(trimSymbols))
		for _, symbol := range trimSymbols {
			trimCutoffs = append(trimCutoffs, openTimes[symbol]-int64(target.windowSize-1)*target.intervalMs)
		}
		if err := target.repo.TrimBeforeBatch(ctx, trimSymbols, trimCutoffs); err != nil {
			slog.Error("rollup trim failed", "symbols", len(trimSymbols), "interval", target.interval, "error", err)
		}

		for _, candle := range candles {
			publishCandle(nc, natsSubject, toEvent(target.interval, candle))
		}
	}
}

func findStore(stores []*intervalStore, interval string) *intervalStore {
	for _, s := range stores {
		if s.interval == interval {
			return s
		}
	}
	return nil
}

func toEvent(interval string, c database.Candle) candleEvent {
	return candleEvent{
		Symbol:     c.Symbol,
		Interval:   interval,
		OpenTime:   c.OpenTime,
		CloseTime:  c.CloseTime,
		Open:       c.Open,
		High:       c.High,
		Low:        c.Low,
		Close:      c.Close,
		VolumeUSDT: c.VolumeUSDT,
	}
}

type symbolAdder interface {
	AddSymbol(ctx context.Context, symbol string)
	RemoveSymbol(symbol string)
}

func handleChanges(ctx context.Context, changes <-chan symbols.SymbolChange, sm symbolAdder, stores []*intervalStore) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				for _, s := range stores {
					if err := s.backfill.BackfillSymbol(ctx, change.Symbol); err != nil {
						slog.Error("backfill new symbol failed", "symbol", change.Symbol, "interval", s.interval, "error", err)
					}
				}
				sm.AddSymbol(ctx, change.Symbol)
			} else {
				sm.RemoveSymbol(change.Symbol)
				for _, s := range stores {
					if err := s.repo.DeleteBySymbol(ctx, change.Symbol); err != nil {
						slog.Error("delete delisted symbol failed", "symbol", change.Symbol, "interval", s.interval, "error", err)
					}
				}
				slog.Info("symbol delisted", "symbol", change.Symbol)
			}
		}
	}
}

func reconcileSymbols(ctx context.Context, stores []*intervalStore, active []string, exchange string) {
	if len(active) == 0 {
		slog.Warn("symbol reconciliation skipped: empty active set", "exchange", exchange)
		return
	}
	activeSet := make(map[string]struct{}, len(active))
	for _, s := range active {
		activeSet[s] = struct{}{}
	}

	for _, s := range stores {
		stored, err := s.repo.DistinctSymbols(ctx)
		if err != nil {
			slog.Error("symbol reconciliation: list stored failed", "exchange", exchange, "interval", s.interval, "error", err)
			continue
		}
		var orphans []string
		for _, symbol := range stored {
			if _, ok := activeSet[symbol]; !ok {
				orphans = append(orphans, symbol)
			}
		}
		if len(orphans) == 0 {
			continue
		}
		pruned := 0
		for _, symbol := range orphans {
			if err := s.repo.DeleteBySymbol(ctx, symbol); err != nil {
				slog.Error("symbol reconciliation: delete failed", "exchange", exchange, "interval", s.interval, "symbol", symbol, "error", err)
				continue
			}
			pruned++
		}
		slog.Info("symbol reconciliation: pruned delisted symbols", "exchange", exchange, "interval", s.interval, "pruned", pruned, "symbols", orphans)
	}
}

func newProxyClient(cfg config.Config) (*binance.ProxyClient, error) {
	return binance.NewProxyClient(
		time.Duration(cfg.BackfillHTTPTimeoutSec)*time.Second,
		time.Duration(cfg.BackfillRequestIntervalMs)*time.Millisecond,
		splitCSV(cfg.BackfillProxies),
	)
}

func backfillConfig(cfg config.Config) backfill.ProxyFetchConfig {
	return backfill.ProxyFetchConfig{
		MaxParallel:       cfg.BackfillMaxParallel,
		MaxRetries:        cfg.BackfillMaxRetriesPerRequest,
		SlowCooldown:      time.Duration(cfg.BackfillSlowProxyCooldownSec) * time.Second,
		RateLimitCooldown: time.Duration(cfg.BackfillRateLimitCooldownSec) * time.Second,
		WeightLimitPerMin: cfg.BackfillWeightLimitPerMin,
		WeightSafetyRatio: cfg.BackfillWeightSafetyRatio,
		WeightCooldown:    time.Duration(cfg.BackfillWeightCooldownSec) * time.Second,
	}
}

func splitCSV(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		out = append(out, p)
	}
	return out
}

func publishCandle(nc *nats.Conn, subject string, event candleEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("marshal candle event failed", "error", err)
		return
	}
	if err := nc.Publish(subject, data); err != nil {
		slog.Error("publish candle event failed", "subject", subject, "error", err)
	}
}

func runBinanceSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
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

	proxyClient, err := newProxyClient(cfg)
	if err != nil {
		slog.Error("proxy client init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("backfill proxy pool ready", "size", proxyClient.PoolSize())

	stores := make([]*intervalStore, 0, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       backfill.NewBinanceSpotBackfill(proxyClient, cfg.BaseURL, backfillConfig(cfg), repo, si.WindowSize, si.Interval, si.IntervalMs),
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update binancespot.KlineUpdate) error {
		tradeCount := update.Kline.TradeCount
		takerBuy := update.Kline.TakerBuyQuoteVolume
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:             update.Symbol,
			OpenTime:           update.Kline.OpenTime,
			CloseTime:          update.Kline.CloseTime,
			Open:               update.Kline.Open,
			High:               update.Kline.High,
			Low:                update.Kline.Low,
			Close:              update.Kline.Close,
			VolumeUSDT:         update.Kline.QuoteVolume,
			TradeCount:         &tradeCount,
			TakerBuyVolumeUSDT: &takerBuy,
		})
	}

	sm := stream.NewBinanceSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle)

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runBybitSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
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

	proxyClient, err := newProxyClient(cfg)
	if err != nil {
		slog.Error("proxy client init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("backfill proxy pool ready", "size", proxyClient.PoolSize())

	stores := make([]*intervalStore, 0, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       backfill.NewBybitSpotBackfill(proxyClient, cfg.BaseURL, backfillConfig(cfg), repo, si.WindowSize, si.Interval, si.IntervalMs),
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update bybitspot.KlineUpdate) error {
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:     update.Symbol,
			OpenTime:   update.Kline.OpenTime,
			CloseTime:  update.Kline.CloseTime,
			Open:       update.Kline.Open,
			High:       update.Kline.High,
			Low:        update.Kline.Low,
			Close:      update.Kline.Close,
			VolumeUSDT: update.Kline.QuoteVolume,
		})
	}

	sm := stream.NewBybitSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle)

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runOkxSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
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

	proxyClient, err := newProxyClient(cfg)
	if err != nil {
		slog.Error("proxy client init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("backfill proxy pool ready", "size", proxyClient.PoolSize())

	stores := make([]*intervalStore, 0, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       backfill.NewOkxSpotBackfill(proxyClient, cfg.BaseURL, backfillConfig(cfg), repo, si.WindowSize, si.Interval, si.IntervalMs),
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update okxspot.KlineUpdate) error {
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:     update.Symbol,
			OpenTime:   update.Kline.OpenTime,
			CloseTime:  update.Kline.CloseTime,
			Open:       update.Kline.Open,
			High:       update.Kline.High,
			Low:        update.Kline.Low,
			Close:      update.Kline.Close,
			VolumeUSDT: update.Kline.QuoteVolume,
		})
	}

	sm := stream.NewOkxSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle)

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runGateSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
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

	proxyClient, err := newProxyClient(cfg)
	if err != nil {
		slog.Error("proxy client init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("backfill proxy pool ready", "size", proxyClient.PoolSize())

	stores := make([]*intervalStore, 0, len(storeIntervals))
	gateBackfills := make(map[string]*backfill.GateSpotBackfill, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		gateBackfill := backfill.NewGateSpotBackfill(proxyClient, cfg.BaseURL, backfillConfig(cfg), repo, si.WindowSize, si.Interval, si.IntervalMs)
		gateBackfills[si.Interval] = gateBackfill
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       gateBackfill,
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update gatespot.KlineUpdate) error {
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:     update.Symbol,
			OpenTime:   update.Kline.OpenTime,
			CloseTime:  update.Kline.CloseTime,
			Open:       update.Kline.Open,
			High:       update.Kline.High,
			Low:        update.Kline.Low,
			Close:      update.Kline.Close,
			VolumeUSDT: update.Kline.QuoteVolume,
		})
	}

	for _, s := range stores {
		if s.rollupFrom != "" {
			continue
		}
		go reconcileGateClosedCandles(ctx, s, store.GetTrading, ready, time.Duration(cfg.GateCandleReconcileDelaySec)*time.Second, cfg.BackfillMaxParallel, gateBackfills[s.interval].FetchGap, func(fetched, confirmed []database.Candle) {
			persistCandles(context.Background(), s, fetched)
			jobs := make([]candleWriteJob, len(confirmed))
			for i, c := range confirmed {
				jobs[i] = candleWriteJob{interval: s.interval, candle: c}
			}
			publishClosedCandles(context.Background(), stores, nc, natsSubject, jobs)
		})
	}

	sm := stream.NewGateSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle, time.Duration(cfg.GateCandleReconcileDelaySec)*time.Second/2)

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runGateFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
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

	proxyClient, err := newProxyClient(cfg)
	if err != nil {
		slog.Error("proxy client init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("backfill proxy pool ready", "size", proxyClient.PoolSize())

	stores := make([]*intervalStore, 0, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       backfill.NewGateFuturesBackfill(proxyClient, cfg.BaseURL, backfillConfig(cfg), repo, si.WindowSize, si.Interval, si.IntervalMs),
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update gatefutures.KlineUpdate) error {
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:     update.Symbol,
			OpenTime:   update.Kline.OpenTime,
			CloseTime:  update.Kline.CloseTime,
			Open:       update.Kline.Open,
			High:       update.Kline.High,
			Low:        update.Kline.Low,
			Close:      update.Kline.Close,
			VolumeUSDT: update.Kline.QuoteVolume,
		})
	}

	sm := stream.NewGateFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle)

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runAsterFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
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

	proxyClient, err := newProxyClient(cfg)
	if err != nil {
		slog.Error("proxy client init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("backfill proxy pool ready", "size", proxyClient.PoolSize())

	stores := make([]*intervalStore, 0, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       backfill.NewAsterFuturesBackfill(proxyClient, cfg.BaseURL, backfillConfig(cfg), repo, si.WindowSize, si.Interval, si.IntervalMs),
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update asterfutures.KlineUpdate) error {
		tradeCount := update.Kline.TradeCount
		takerBuy := update.Kline.TakerBuyQuoteVolume
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:             update.Symbol,
			OpenTime:           update.Kline.OpenTime,
			CloseTime:          update.Kline.CloseTime,
			Open:               update.Kline.Open,
			High:               update.Kline.High,
			Low:                update.Kline.Low,
			Close:              update.Kline.Close,
			VolumeUSDT:         update.Kline.QuoteVolume,
			TradeCount:         &tradeCount,
			TakerBuyVolumeUSDT: &takerBuy,
		})
	}

	sm := stream.NewAsterFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle)

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runAsterSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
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

	proxyClient, err := newProxyClient(cfg)
	if err != nil {
		slog.Error("proxy client init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("backfill proxy pool ready", "size", proxyClient.PoolSize())

	stores := make([]*intervalStore, 0, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       backfill.NewAsterSpotBackfill(proxyClient, cfg.BaseURL, backfillConfig(cfg), repo, si.WindowSize, si.Interval, si.IntervalMs),
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update asterspot.KlineUpdate) error {
		tradeCount := update.Kline.TradeCount
		takerBuy := update.Kline.TakerBuyQuoteVolume
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:             update.Symbol,
			OpenTime:           update.Kline.OpenTime,
			CloseTime:          update.Kline.CloseTime,
			Open:               update.Kline.Open,
			High:               update.Kline.High,
			Low:                update.Kline.Low,
			Close:              update.Kline.Close,
			VolumeUSDT:         update.Kline.QuoteVolume,
			TradeCount:         &tradeCount,
			TakerBuyVolumeUSDT: &takerBuy,
		})
	}

	sm := stream.NewAsterSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle)

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runBitgetFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
	for _, interval := range wsIntervals {
		if bitgetfutures.IntervalMs(interval) == 0 {
			slog.Error("unsupported bitget interval", "interval", interval)
			os.Exit(1)
		}
	}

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

	proxyClient, err := newProxyClient(cfg)
	if err != nil {
		slog.Error("proxy client init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("backfill proxy pool ready", "size", proxyClient.PoolSize())

	stores := make([]*intervalStore, 0, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       backfill.NewBitgetFuturesBackfill(proxyClient, cfg.BaseURL, backfillConfig(cfg), repo, si.WindowSize, si.Interval, si.IntervalMs),
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update bitgetfutures.KlineUpdate) error {
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:     update.Symbol,
			OpenTime:   update.Kline.OpenTime,
			CloseTime:  update.Kline.CloseTime,
			Open:       update.Kline.Open,
			High:       update.Kline.High,
			Low:        update.Kline.Low,
			Close:      update.Kline.Close,
			VolumeUSDT: update.Kline.QuoteVolume,
		})
	}

	wsProxies, err := parseProxyURLs(cfg.BackfillProxies)
	if err != nil {
		slog.Error("ws proxy parse failed", "error", err)
		os.Exit(1)
	}
	slog.Info("bitget kline ws proxies", "count", len(wsProxies))
	sm := stream.NewBitgetFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle, wsProxies)

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runBitgetSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
	for _, interval := range wsIntervals {
		if bitgetspot.IntervalMs(interval) == 0 {
			slog.Error("unsupported bitget interval", "interval", interval)
			os.Exit(1)
		}
	}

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

	proxyClient, err := newProxyClient(cfg)
	if err != nil {
		slog.Error("proxy client init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("backfill proxy pool ready", "size", proxyClient.PoolSize())

	stores := make([]*intervalStore, 0, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       backfill.NewBitgetSpotBackfill(proxyClient, cfg.BaseURL, backfillConfig(cfg), repo, si.WindowSize, si.Interval, si.IntervalMs),
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update bitgetspot.KlineUpdate) error {
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:     update.Symbol,
			OpenTime:   update.Kline.OpenTime,
			CloseTime:  update.Kline.CloseTime,
			Open:       update.Kline.Open,
			High:       update.Kline.High,
			Low:        update.Kline.Low,
			Close:      update.Kline.Close,
			VolumeUSDT: update.Kline.QuoteVolume,
		})
	}

	wsProxies, err := parseProxyURLs(cfg.BackfillProxies)
	if err != nil {
		slog.Error("ws proxy parse failed", "error", err)
		os.Exit(1)
	}
	slog.Info("bitget kline ws proxies", "count", len(wsProxies))
	sm := stream.NewBitgetSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle, wsProxies)

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func parseProxyURLs(raw string) ([]*url.URL, error) {
	parts := splitCSV(raw)
	result := make([]*url.URL, 0, len(parts))
	for i, part := range parts {
		u, err := url.Parse(part)
		if err != nil {
			return nil, fmt.Errorf("proxy %d has an invalid address", i+1)
		}
		result = append(result, u)
	}
	return result, nil
}

func runHyperliquidFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
	for _, interval := range wsIntervals {
		if hlfutures.IntervalMs(interval) == 0 {
			slog.Error("unsupported hyperliquid interval", "interval", interval)
			os.Exit(1)
		}
	}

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

	api := hlfutures.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.BaseURL}, &http.Client{Timeout: time.Duration(cfg.BackfillHTTPTimeoutSec) * time.Second})

	stores := make([]*intervalStore, 0, len(storeIntervals))
	hyperliquidBackfills := make(map[string]kucoinGapFetcher, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       newHyperliquidFuturesBackfill(api, cfg.HyperliquidBackfillRequestsPerMin, backfillConfig(cfg), repo, si, hyperliquidBackfills),
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update hlfutures.KlineUpdate) error {
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:     update.Symbol,
			OpenTime:   update.Kline.OpenTime,
			CloseTime:  update.Kline.CloseTime,
			Open:       update.Kline.Open,
			High:       update.Kline.High,
			Low:        update.Kline.Low,
			Close:      update.Kline.Close,
			VolumeUSDT: update.Kline.QuoteVolume,
		})
	}

	sm := stream.NewHyperliquidFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle, time.Duration(cfg.HyperliquidCandleReconcileDelaySec)*time.Second/2, nil)

	for _, s := range stores {
		if s.rollupFrom != "" {
			continue
		}
		go reconcileKucoinClosedCandles(ctx, s, store.GetTrading, ready, time.Duration(cfg.HyperliquidCandleReconcileDelaySec)*time.Second, cfg.BackfillMaxParallel, hyperliquidBackfills[s.interval].FetchGap, func(fetched, confirmed []database.Candle) {
			persistCandles(context.Background(), s, fetched)
			jobs := make([]candleWriteJob, len(confirmed))
			for i, c := range confirmed {
				jobs[i] = candleWriteJob{interval: s.interval, candle: c}
			}
			publishClosedCandles(context.Background(), stores, nc, natsSubject, jobs)
		})
	}

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func newHyperliquidFuturesBackfill(api *hlfutures.API, requestsPerMin int, fetchCfg backfill.ProxyFetchConfig, repo *database.CandlesRepo, si config.StoreInterval, gaps map[string]kucoinGapFetcher) *backfill.HyperliquidFuturesBackfill {
	b := backfill.NewHyperliquidFuturesBackfill(api, requestsPerMin, fetchCfg, repo, si.WindowSize, si.Interval, si.IntervalMs)
	gaps[si.Interval] = b
	return b
}

func runKucoinFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
	for _, interval := range wsIntervals {
		if kucoinfutures.IntervalMs(interval) == 0 {
			slog.Error("unsupported bitget interval", "interval", interval)
			os.Exit(1)
		}
	}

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

	proxyClient, err := newProxyClient(cfg)
	if err != nil {
		slog.Error("proxy client init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("backfill proxy pool ready", "size", proxyClient.PoolSize())

	stores := make([]*intervalStore, 0, len(storeIntervals))
	kucoinBackfills := make(map[string]kucoinGapFetcher, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       newKucoinFuturesBackfill(proxyClient, cfg, backfillConfig(cfg), repo, si, kucoinBackfills),
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update kucoinfutures.KlineUpdate) error {
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:     update.Symbol,
			OpenTime:   update.Kline.OpenTime,
			CloseTime:  update.Kline.CloseTime,
			Open:       update.Kline.Open,
			High:       update.Kline.High,
			Low:        update.Kline.Low,
			Close:      update.Kline.Close,
			VolumeUSDT: update.Kline.QuoteVolume,
		})
	}

	wsProxies, err := parseProxyURLs(cfg.BackfillProxies)
	if err != nil {
		slog.Error("ws proxy parse failed", "error", err)
		os.Exit(1)
	}
	slog.Info("bitget kline ws proxies", "count", len(wsProxies))
	sm := stream.NewKucoinFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle, time.Duration(cfg.KucoinCandleReconcileDelaySec)*time.Second/2, wsProxies)

	for _, s := range stores {
		if s.rollupFrom != "" {
			continue
		}
		go reconcileKucoinClosedCandles(ctx, s, store.GetTrading, ready, time.Duration(cfg.KucoinCandleReconcileDelaySec)*time.Second, cfg.BackfillMaxParallel, kucoinBackfills[s.interval].FetchGap, func(fetched, confirmed []database.Candle) {
			persistCandles(context.Background(), s, fetched)
			jobs := make([]candleWriteJob, len(confirmed))
			for i, c := range confirmed {
				jobs[i] = candleWriteJob{interval: s.interval, candle: c}
			}
			publishClosedCandles(context.Background(), stores, nc, natsSubject, jobs)
		})
	}

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runKucoinSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, pool, backfillPool *pgxpool.Pool, wsIntervals []string, storeIntervals []config.StoreInterval, natsSubject string, ready *atomic.Bool) {
	for _, interval := range wsIntervals {
		if kucoinspot.IntervalMs(interval) == 0 {
			slog.Error("unsupported bitget interval", "interval", interval)
			os.Exit(1)
		}
	}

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

	proxyClient, err := newProxyClient(cfg)
	if err != nil {
		slog.Error("proxy client init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("backfill proxy pool ready", "size", proxyClient.PoolSize())

	stores := make([]*intervalStore, 0, len(storeIntervals))
	kucoinBackfills := make(map[string]kucoinGapFetcher, len(storeIntervals))
	for _, si := range storeIntervals {
		repo := database.NewCandlesRepo(backfillPool, cfg.Exchange, cfg.MarketType, si.Interval)
		stores = append(stores, &intervalStore{
			interval:       si.Interval,
			intervalMs:     si.IntervalMs,
			windowSize:     si.WindowSize,
			rollupFrom:     si.RollupFrom,
			trimIntervalMs: int64(cfg.CandleTrimIntervalSeconds) * 1000,
			repo:           database.NewCandlesRepo(pool, cfg.Exchange, cfg.MarketType, si.Interval),
			backfill:       newKucoinSpotBackfill(proxyClient, cfg, backfillConfig(cfg), repo, si, kucoinBackfills),
		})
	}

	reconcileSymbols(ctx, stores, symbolNames, cfg.Exchange)

	slog.Info("starting backfill")
	go func() {
		for _, s := range stores {
			s.backfill.BackfillAll(ctx, symbolNames)
		}
		ready.Store(true)
		slog.Info("backfill complete")
	}()

	writes := newCandleWriteQueue(cfg.CandleWriteWorkers, cfg.CandleWriteQueueSize, time.Duration(cfg.CandleWriteBatchDelayMs)*time.Millisecond, func(jobs []candleWriteJob) {
		handleClosedCandles(stores, nc, natsSubject, jobs)
	})
	defer writes.close()
	slog.Info("candle write queue started", "workers", cfg.CandleWriteWorkers, "capacity_per_worker", cfg.CandleWriteQueueSize)

	onCandle := func(update kucoinspot.KlineUpdate) error {
		return writes.enqueue(update.Interval, database.Candle{
			Symbol:     update.Symbol,
			OpenTime:   update.Kline.OpenTime,
			CloseTime:  update.Kline.CloseTime,
			Open:       update.Kline.Open,
			High:       update.Kline.High,
			Low:        update.Kline.Low,
			Close:      update.Kline.Close,
			VolumeUSDT: update.Kline.QuoteVolume,
		})
	}

	wsProxies, err := parseProxyURLs(cfg.BackfillProxies)
	if err != nil {
		slog.Error("ws proxy parse failed", "error", err)
		os.Exit(1)
	}
	slog.Info("bitget kline ws proxies", "count", len(wsProxies))
	sm := stream.NewKucoinSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, wsIntervals, store.GetTrading, onCandle, time.Duration(cfg.KucoinCandleReconcileDelaySec)*time.Second/2, wsProxies)

	for _, s := range stores {
		if s.rollupFrom != "" {
			continue
		}
		go reconcileKucoinClosedCandles(ctx, s, store.GetTrading, ready, time.Duration(cfg.KucoinCandleReconcileDelaySec)*time.Second, cfg.BackfillMaxParallel, kucoinBackfills[s.interval].FetchGap, func(fetched, confirmed []database.Candle) {
			persistCandles(context.Background(), s, fetched)
			jobs := make([]candleWriteJob, len(confirmed))
			for i, c := range confirmed {
				jobs[i] = candleWriteJob{interval: s.interval, candle: c}
			}
			publishClosedCandles(context.Background(), stores, nc, natsSubject, jobs)
		})
	}

	go handleChanges(ctx, changes, sm, stores)

	slog.Info("candles started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

type kucoinGapFetcher interface {
	FetchGap(ctx context.Context, symbol string, gap backfill.Gap) ([]database.Candle, error)
}

func newKucoinFuturesBackfill(client *binance.ProxyClient, cfg config.Config, fetchCfg backfill.ProxyFetchConfig, repo *database.CandlesRepo, si config.StoreInterval, gaps map[string]kucoinGapFetcher) *backfill.KucoinFuturesBackfill {
	b := backfill.NewKucoinFuturesBackfill(client, cfg.BaseURL, fetchCfg, repo, si.WindowSize, si.Interval, si.IntervalMs)
	gaps[si.Interval] = b
	return b
}

func newKucoinSpotBackfill(client *binance.ProxyClient, cfg config.Config, fetchCfg backfill.ProxyFetchConfig, repo *database.CandlesRepo, si config.StoreInterval, gaps map[string]kucoinGapFetcher) *backfill.KucoinSpotBackfill {
	b := backfill.NewKucoinSpotBackfill(client, cfg.BaseURL, fetchCfg, repo, si.WindowSize, si.Interval, si.IntervalMs)
	gaps[si.Interval] = b
	return b
}
