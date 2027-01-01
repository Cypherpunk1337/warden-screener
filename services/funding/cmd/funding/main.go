package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"warden/services/funding/internal/api"
	"warden/services/funding/internal/config"
	"warden/services/funding/internal/store"
	"warden/services/funding/internal/stream"
	"warden/services/funding/internal/symbols"
)

type fundingEvent struct {
	Symbol          string  `json:"symbol"`
	BaseAsset       string  `json:"base_asset"`
	Exchange        string  `json:"exchange"`
	MarketType      string  `json:"market_type"`
	Rate            float64 `json:"rate"`
	NextFundingTime int64   `json:"next_funding_time"`
	Timestamp       int64   `json:"timestamp"`
}

type symbolManager interface {
	AddSymbol(ctx context.Context, symbol string)
	RemoveSymbol(symbol string)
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

	nc, err := nats.Connect(cfg.NatsURL)
	if err != nil {
		slog.Error("nats connect failed", "error", err)
		os.Exit(1)
	}
	defer nc.Close()

	st := store.New()

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	var ready atomic.Bool

	handler := api.NewHandler(cfg.Exchange, cfg.MarketType, st)
	mux := http.NewServeMux()
	handler.Register(mux)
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
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server error", "error", err)
		}
	}()

	subject := "funding.updated." + cfg.Exchange + "." + cfg.MarketType
	go publishLoop(ctx, nc, subject, cfg.Exchange, cfg.MarketType, st, time.Duration(cfg.PublishIntervalSec)*time.Second)

	key := cfg.Exchange + ":" + cfg.MarketType
	switch key {
	case "binance:futures":
		runBinanceFutures(ctx, cfg, nc, st, &ready)
	case "bybit:linear":
		runBybitLinear(ctx, cfg, nc, st, &ready)
	case "okx:swap":
		runOkxSwap(ctx, cfg, nc, st, &ready)
	case "aster:futures":
		runAsterFutures(ctx, cfg, nc, st, &ready)
	case "gate:futures":
		runGateFutures(ctx, cfg, nc, st, &ready)
	case "bitget:futures":
		runBitgetFutures(ctx, cfg, nc, st, &ready)
	case "hyperliquid:futures":
		runHyperliquidFutures(ctx, cfg, nc, st, &ready)
	case "kucoin:futures":
		runKucoinFutures(ctx, cfg, nc, st, &ready)
	default:
		slog.Error("unsupported exchange/market", "key", key)
		os.Exit(1)
	}
}

func runBinanceFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, st *store.Store, ready *atomic.Bool) {
	symStore := symbols.NewStore()
	ss := symbols.NewBinanceSync(cfg.SymbolsAPIURL, cfg.MarketType, symStore)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	onUpdate := func(symbol string, rate float64, nextFundingTime int64) {
		sym, ok := symStore.Get(symbol)
		if !ok {
			return
		}
		st.Update(symbol, sym.BaseAsset, rate, nextFundingTime, time.Now())
	}

	sm := stream.NewBinanceStreamManager(cfg.WsURL, onUpdate)

	changes := ss.OnChange()
	go handleChanges(ctx, changes, sm, st)

	ready.Store(true)
	slog.Info("funding started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symStore.GetTrading()))
	sm.Run(ctx)
}

func runAsterFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, st *store.Store, ready *atomic.Bool) {
	symStore := symbols.NewStore()
	ss := symbols.NewAsterSync(cfg.SymbolsAPIURL, cfg.MarketType, symStore)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	onUpdate := func(symbol string, rate float64, nextFundingTime int64) {
		sym, ok := symStore.Get(symbol)
		if !ok {
			return
		}
		st.Update(symbol, sym.BaseAsset, rate, nextFundingTime, time.Now())
	}

	sm := stream.NewAsterStreamManager(cfg.WsURL, onUpdate)

	changes := ss.OnChange()
	go handleChanges(ctx, changes, sm, st)

	ready.Store(true)
	slog.Info("funding started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symStore.GetTrading()))
	sm.Run(ctx)
}

func runBybitLinear(ctx context.Context, cfg config.Config, nc *nats.Conn, st *store.Store, ready *atomic.Bool) {
	symStore := symbols.NewStore()
	ss := symbols.NewBybitSync(cfg.SymbolsAPIURL, cfg.MarketType, symStore)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := symStore.GetTrading()

	onUpdate := func(symbol string, rate float64, nextFundingTime int64) {
		sym, ok := symStore.Get(symbol)
		if !ok {
			return
		}
		st.Update(symbol, sym.BaseAsset, rate, nextFundingTime, time.Now())
	}

	sm := stream.NewBybitStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, symStore.GetTrading, onUpdate)

	changes := ss.OnChange()
	go handleChanges(ctx, changes, sm, st)

	ready.Store(true)
	slog.Info("funding started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runOkxSwap(ctx context.Context, cfg config.Config, nc *nats.Conn, st *store.Store, ready *atomic.Bool) {
	symStore := symbols.NewStore()
	ss := symbols.NewOkxSync(cfg.SymbolsAPIURL, cfg.MarketType, symStore)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := symStore.GetTrading()

	onUpdate := func(symbol string, rate float64, nextFundingTime int64) {
		sym, ok := symStore.Get(symbol)
		if !ok {
			return
		}
		st.Update(symbol, sym.BaseAsset, rate, nextFundingTime, time.Now())
	}

	sm := stream.NewOkxStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, symStore.GetTrading, onUpdate)

	changes := ss.OnChange()
	go handleChanges(ctx, changes, sm, st)

	ready.Store(true)
	slog.Info("funding started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runGateFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, st *store.Store, ready *atomic.Bool) {
	symStore := symbols.NewStore()
	ss := symbols.NewGateSync(cfg.SymbolsAPIURL, cfg.MarketType, symStore)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	symbolNames := symStore.GetTrading()

	onUpdate := func(symbol string, rate float64, nextFundingTime int64) {
		sym, ok := symStore.Get(symbol)
		if !ok {
			return
		}
		st.Update(symbol, sym.BaseAsset, rate, nextFundingTime, time.Now())
	}

	sm := stream.NewGateStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, symStore.GetTrading, onUpdate)

	changes := ss.OnChange()
	go handleChanges(ctx, changes, sm, st)

	ready.Store(true)
	slog.Info("funding started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func handleChanges(ctx context.Context, changes <-chan symbols.SymbolChange, sm symbolManager, st *store.Store) {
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
				st.Remove(change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func publishLoop(ctx context.Context, nc *nats.Conn, subject, exchange, marketType string, st *store.Store, interval time.Duration) {
	if interval <= 0 {
		slog.Error("publish interval must be > 0")
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			changed := st.CollectChangedAndMarkPublished(now)
			for _, item := range changed {
				if item.NextFundingTime == 0 {
					continue
				}
				event := fundingEvent{
					Symbol:          item.Symbol,
					BaseAsset:       item.BaseAsset,
					Exchange:        exchange,
					MarketType:      marketType,
					Rate:            item.Rate,
					NextFundingTime: item.NextFundingTime,
					Timestamp:       now.UnixMilli(),
				}
				data, err := json.Marshal(event)
				if err != nil {
					slog.Error("marshal funding event failed", "error", err)
					continue
				}
				if err := nc.Publish(subject, data); err != nil {
					slog.Error("publish funding event failed", "subject", subject, "error", err)
				}
			}
		}
	}
}

func runHyperliquidFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, st *store.Store, ready *atomic.Bool) {
	symStore := symbols.NewStore()
	ss := symbols.NewHyperliquidSync(cfg.SymbolsAPIURL, cfg.MarketType, symStore)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	onUpdate := func(symbol string, rate float64, nextFundingTime int64) {
		sym, ok := symStore.Get(symbol)
		if !ok || sym.Status != "TRADING" {
			return
		}
		st.Update(symbol, sym.BaseAsset, rate, nextFundingTime, time.Now())
	}

	poller := stream.NewHyperliquidPoller(cfg.BaseURL, time.Duration(cfg.PollIntervalSec)*time.Second, onUpdate)

	changes := ss.OnChange()
	go handleChanges(ctx, changes, poller, st)

	ready.Store(true)
	slog.Info("funding started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symStore.GetTrading()))
	poller.Run(ctx)
}

func runBitgetFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, st *store.Store, ready *atomic.Bool) {
	symStore := symbols.NewStore()
	ss := symbols.NewBitgetSync(cfg.SymbolsAPIURL, cfg.MarketType, symStore)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	onUpdate := func(symbol string, rate float64, nextFundingTime int64) {
		sym, ok := symStore.Get(symbol)
		if !ok || sym.Status != "TRADING" {
			return
		}
		st.Update(symbol, sym.BaseAsset, rate, nextFundingTime, time.Now())
	}

	poller := stream.NewBitgetPoller(cfg.BaseURL, time.Duration(cfg.PollIntervalSec)*time.Second, onUpdate)

	changes := ss.OnChange()
	go handleChanges(ctx, changes, poller, st)

	ready.Store(true)
	slog.Info("funding started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symStore.GetTrading()))
	poller.Run(ctx)
}

func runKucoinFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, st *store.Store, ready *atomic.Bool) {
	symStore := symbols.NewStore()
	ss := symbols.NewKucoinSync(cfg.SymbolsAPIURL, cfg.MarketType, symStore)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	onUpdate := func(symbol string, rate float64, nextFundingTime int64) {
		sym, ok := symStore.Get(symbol)
		if !ok || sym.Status != "TRADING" {
			return
		}
		st.Update(symbol, sym.BaseAsset, rate, nextFundingTime, time.Now())
	}

	sm := stream.NewKucoinStreamManager(cfg.WsURL, onUpdate)

	changes := ss.OnChange()
	go handleChanges(ctx, changes, sm, st)

	ready.Store(true)
	slog.Info("funding started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symStore.GetTrading()))
	sm.Run(ctx)
}
