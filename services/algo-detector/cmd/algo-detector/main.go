package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"warden/services/algo-detector/internal/config"
	"warden/services/algo-detector/internal/database"
	"warden/services/algo-detector/internal/stream"
	"warden/services/algo-detector/internal/symbols"
)

type symbolManager interface {
	AddSymbol(ctx context.Context, symbol string)
	RemoveSymbol(symbol string)
}

func main() {
	cfg, err := config.FromEnv()
	if err != nil {
		slog.Error("config load failed", "error", err)
		os.Exit(1)
	}
	if err := validate(cfg); err != nil {
		slog.Error("config invalid", "error", err)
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

	repo := database.NewSeriesRepo(pool)
	queue := newSeriesWriteQueue(repo)
	go queue.run(ctx, time.Duration(cfg.DBFlushMs)*time.Millisecond)
	go startRetention(ctx, repo, cfg)

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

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
		runBinanceFutures(ctx, cfg, nc, queue, &ready)
	case "binance:spot":
		runBinanceSpot(ctx, cfg, nc, queue, &ready)
	case "bybit:linear":
		runBybitLinear(ctx, cfg, nc, queue, &ready)
	case "bybit:spot":
		runBybitSpot(ctx, cfg, nc, queue, &ready)
	case "okx:swap":
		runOkxSwap(ctx, cfg, nc, queue, &ready)
	case "okx:spot":
		runOkxSpot(ctx, cfg, nc, queue, &ready)
	case "gate:futures":
		runGateFutures(ctx, cfg, nc, queue, &ready)
	case "gate:spot":
		runGateSpot(ctx, cfg, nc, queue, &ready)
	case "aster:futures":
		runAsterFutures(ctx, cfg, nc, queue, &ready)
	case "aster:spot":
		runAsterSpot(ctx, cfg, nc, queue, &ready)
	case "bitget:futures":
		runBitgetFutures(ctx, cfg, nc, queue, &ready)
	case "bitget:spot":
		runBitgetSpot(ctx, cfg, nc, queue, &ready)
	case "kucoin:futures":
		runKucoinFutures(ctx, cfg, nc, queue, &ready)
	case "kucoin:spot":
		runKucoinSpot(ctx, cfg, nc, queue, &ready)
	case "hyperliquid:futures":
		runHyperliquidFutures(ctx, cfg, nc, queue, &ready)
	default:
		slog.Error("unsupported exchange/market", "key", key)
		os.Exit(1)
	}
}

func runBinanceFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBinanceSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewBinanceStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func runBinanceSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBinanceSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewBinanceSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func runBybitLinear(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBybitSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewBybitStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func runBybitSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBybitSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewBybitSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func runOkxSwap(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewOkxSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewOkxStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, multiplierOf(store), p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func runOkxSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewOkxSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewOkxSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func runGateFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewGateSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewGateFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, multiplierOf(store), p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func runGateSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewGateSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewGateSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func runAsterFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewAsterSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewAsterFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func runAsterSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewAsterSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewAsterSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func runBitgetFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBitgetSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewBitgetFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func runBitgetSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBitgetSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewBitgetSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func runKucoinFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewKucoinSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewKucoinFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, multiplierOf(store), p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func runKucoinSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewKucoinSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewKucoinSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func runHyperliquidFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, queue *seriesWriteQueue, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewHyperliquidSync(cfg.SymbolsAPIURL, cfg.MarketType, store)
	symbolNames := loadSymbols(ctx, nc, ss, store)
	p := newPipeline(ctx, cfg, nc, queue, store)
	sm := stream.NewHyperliquidFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, p.onTrade)
	start(ctx, cfg, sm, ss.OnChange(), symbolNames, ready)
}

func multiplierOf(store *symbols.Store) func(symbol string) float64 {
	return func(symbol string) float64 {
		sym, ok := store.Get(symbol)
		if !ok {
			return 0
		}
		return sym.Multiplier
	}
}

func handleChanges(ctx context.Context, changes <-chan symbols.SymbolChange, sm symbolManager) {
	for {
		select {
		case <-ctx.Done():
			return
		case change := <-changes:
			if change.Active {
				sm.AddSymbol(ctx, change.Symbol)
				slog.Info("symbol added", "symbol", change.Symbol)
			} else {
				sm.RemoveSymbol(change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func startRetention(ctx context.Context, repo *database.SeriesRepo, cfg config.Config) {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cutoff := time.Now().Add(-time.Duration(cfg.RetentionHours) * time.Hour)
			deleted, err := repo.DeleteOlderThan(ctx, cfg.Exchange, cfg.MarketType, cutoff)
			if err != nil {
				slog.Error("algo series retention failed", "error", err)
				continue
			}
			if deleted > 0 {
				slog.Info("algo series retention", "deleted", deleted, "cutoff", cutoff)
			}
		}
	}
}
