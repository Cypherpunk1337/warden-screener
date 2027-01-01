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

	"warden/services/uptick-detector/internal/config"
	"warden/services/uptick-detector/internal/detector"
	"warden/services/uptick-detector/internal/stream"
	"warden/services/uptick-detector/internal/symbols"
)

type uptickEvent struct {
	Symbol     string  `json:"symbol"`
	BaseAsset  string  `json:"base_asset"`
	Exchange   string  `json:"exchange"`
	MarketType string  `json:"market_type"`
	Direction  string  `json:"direction"`
	Price      float64 `json:"price"`
	Limit      float64 `json:"limit"`
	GapTicks   float64 `json:"gap_ticks"`
	WallUSD    float64 `json:"wall_usd"`
	Imb        float64 `json:"imb"`
	DurationS  float64 `json:"duration_s,omitempty"`
	Touches    int     `json:"touches,omitempty"`
	WallMaxUSD float64 `json:"wall_max_usd,omitempty"`
	ImbMax     float64 `json:"imb_max,omitempty"`
	Timestamp  int64   `json:"timestamp"`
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

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	var ready atomic.Bool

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
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server error", "error", err)
		}
	}()

	key := cfg.Exchange + ":" + cfg.MarketType
	switch key {
	case "okx:swap":
		runOkxSwap(ctx, cfg, nc, &ready)
	case "bybit:linear":
		runBybitLinear(ctx, cfg, nc, &ready)
	default:
		slog.Error("unsupported exchange/market", "key", key)
		os.Exit(1)
	}
}

func detectorConfig(cfg config.Config) detector.Config {
	return detector.Config{
		PinToleranceTicks:   cfg.PinToleranceTicks,
		PinBeyondTicks:      cfg.PinBeyondTicks,
		PinHold:             time.Duration(cfg.PinHoldMS) * time.Millisecond,
		ReleaseRetreatTicks: cfg.ReleaseRetreatTicks,
		WallGoneImb:         cfg.WallGoneImb,
		WallGoneMinPeakImb:  cfg.WallGoneMinPeakImb,
		WallGoneHold:        time.Duration(cfg.WallGoneHoldMS) * time.Millisecond,
	}
}

func newCallbacks(cfg config.Config, nc *nats.Conn, symStore *symbols.Store) detector.Callbacks {
	publish := func(event string, e detector.Event) {
		subject := "uptick." + event + "." + cfg.Exchange + "." + cfg.MarketType
		baseAsset := ""
		if sym, ok := symStore.Get(e.Symbol); ok {
			baseAsset = sym.BaseAsset
		}
		payload := uptickEvent{
			Symbol:     e.Symbol,
			BaseAsset:  baseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  e.Direction,
			Price:      e.Price,
			Limit:      e.Limit,
			GapTicks:   e.GapTicks,
			WallUSD:    e.WallUSD,
			Imb:        e.Imb,
			DurationS:  e.DurationS,
			Touches:    e.Touches,
			WallMaxUSD: e.WallMaxUSD,
			ImbMax:     e.ImbMax,
			Timestamp:  time.Now().UnixMilli(),
		}
		data, err := json.Marshal(payload)
		if err != nil {
			slog.Error("marshal uptick event failed", "error", err)
			return
		}
		if err := nc.Publish(subject, data); err != nil {
			slog.Error("publish uptick event failed", "subject", subject, "error", err)
			return
		}
		slog.Info("uptick event", "subject", subject, "symbol", e.Symbol, "direction", e.Direction, "wall_usd", e.WallUSD, "imb", e.Imb, "duration_s", e.DurationS, "touches", e.Touches)
	}

	return detector.Callbacks{
		OnPinned:   func(e detector.Event) { publish("pinned", e) },
		OnWallGone: func(e detector.Event) { publish("wall_gone", e) },
		OnReleased: func(e detector.Event) { publish("released", e) },
	}
}

func runOkxSwap(ctx context.Context, cfg config.Config, nc *nats.Conn, ready *atomic.Bool) {
	symStore := symbols.NewStore(symbols.OkxLiveStatus)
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
	sm := stream.NewOkxStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, symStore, detectorConfig(cfg), newCallbacks(cfg, nc, symStore))

	changes := ss.OnChange()
	go handleOkxChanges(ctx, changes, sm)

	ready.Store(true)
	slog.Info("uptick-detector started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runBybitLinear(ctx context.Context, cfg config.Config, nc *nats.Conn, ready *atomic.Bool) {
	symStore := symbols.NewStore(symbols.BybitTradingStatus)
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
	sm := stream.NewBybitStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, symStore, detectorConfig(cfg), newCallbacks(cfg, nc, symStore))

	changes := ss.OnChange()
	go handleBybitChanges(ctx, changes, sm)

	ready.Store(true)
	slog.Info("uptick-detector started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func handleOkxChanges(ctx context.Context, changes <-chan symbols.SymbolChange, sm *stream.OkxStreamManager) {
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

func handleBybitChanges(ctx context.Context, changes <-chan symbols.SymbolChange, sm *stream.BybitStreamManager) {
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
