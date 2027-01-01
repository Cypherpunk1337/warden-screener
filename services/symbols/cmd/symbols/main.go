package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	asterFutures "warden/exchange-clients/aster/futures"
	asterSpot "warden/exchange-clients/aster/spot"
	"warden/exchange-clients/binance/futures"
	"warden/exchange-clients/binance/spot"
	bitgetFutures "warden/exchange-clients/bitget/futures"
	bitgetSpot "warden/exchange-clients/bitget/spot"
	bybitLinear "warden/exchange-clients/bybit/linear"
	bybitSpot "warden/exchange-clients/bybit/spot"
	exchConfig "warden/exchange-clients/config"
	gateFutures "warden/exchange-clients/gate/futures"
	gateSpot "warden/exchange-clients/gate/spot"
	hyperliquidFutures "warden/exchange-clients/hyperliquid/futures"
	kucoinFutures "warden/exchange-clients/kucoin/futures"
	kucoinSpot "warden/exchange-clients/kucoin/spot"
	okxSpot "warden/exchange-clients/okx/spot"
	okxSwap "warden/exchange-clients/okx/swap"
	"warden/services/symbols/internal/api"
	"warden/services/symbols/internal/config"
	"warden/services/symbols/internal/database"
	"warden/services/symbols/internal/poller"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.FromEnv()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	nc, err := nats.Connect(cfg.NatsURL)
	if err != nil {
		slog.Error("failed to connect to nats", "error", err)
		os.Exit(1)
	}
	defer nc.Close()

	httpClient := &http.Client{Timeout: 60 * time.Second}

	binanceSpotAPI := spot.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.BinanceSpotBaseURL}, httpClient)
	binanceFuturesAPI := futures.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.BinanceFuturesBaseURL}, httpClient)
	bybitSpotAPI := bybitSpot.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.BybitSpotBaseURL}, httpClient)
	bybitLinearAPI := bybitLinear.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.BybitLinearBaseURL}, httpClient)
	bitgetSpotAPI := bitgetSpot.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.BitgetSpotBaseURL}, httpClient)
	bitgetFuturesAPI := bitgetFutures.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.BitgetFuturesBaseURL}, httpClient)
	gateSpotAPI := gateSpot.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.GateSpotBaseURL}, httpClient)
	gateFuturesAPI := gateFutures.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.GateFuturesBaseURL}, httpClient)
	asterSpotAPI := asterSpot.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.AsterSpotBaseURL}, httpClient)
	asterFuturesAPI := asterFutures.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.AsterFuturesBaseURL}, httpClient)
	kucoinSpotAPI := kucoinSpot.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.KucoinSpotBaseURL}, httpClient)
	kucoinFuturesAPI := kucoinFutures.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.KucoinFuturesBaseURL}, httpClient)
	hyperliquidFuturesAPI := hyperliquidFutures.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.HyperliquidBaseURL}, httpClient)
	okxSpotAPI := okxSpot.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.OkxSpotBaseURL}, httpClient)
	okxSwapAPI := okxSwap.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.OkxSwapBaseURL}, httpClient)

	binanceSpotRepo := database.NewBinanceSpotSymbolRepo(pool)
	binanceFuturesRepo := database.NewBinanceFuturesSymbolRepo(pool)
	bybitSpotRepo := database.NewBybitSpotSymbolRepo(pool)
	bybitLinearRepo := database.NewBybitLinearSymbolRepo(pool)
	bitgetSpotRepo := database.NewBitgetSpotSymbolRepo(pool)
	bitgetFuturesRepo := database.NewBitgetFuturesSymbolRepo(pool)
	gateSpotRepo := database.NewGateSpotSymbolRepo(pool)
	gateFuturesRepo := database.NewGateFuturesSymbolRepo(pool)
	asterSpotRepo := database.NewAsterSpotSymbolRepo(pool)
	asterFuturesRepo := database.NewAsterFuturesSymbolRepo(pool)
	kucoinSpotRepo := database.NewKucoinSpotSymbolRepo(pool)
	kucoinFuturesRepo := database.NewKucoinFuturesSymbolRepo(pool)
	hyperliquidFuturesRepo := database.NewHyperliquidFuturesSymbolRepo(pool)
	okxSpotRepo := database.NewOkxSpotSymbolRepo(pool)
	okxSwapRepo := database.NewOkxSwapSymbolRepo(pool)

	binanceSpotPoller := poller.NewBinanceSpotPoller(binanceSpotAPI, binanceSpotRepo, nc, pool, cfg.PollInterval)
	binanceFuturesPoller := poller.NewBinanceFuturesPoller(binanceFuturesAPI, binanceFuturesRepo, nc, cfg.PollInterval)
	bybitSpotPoller := poller.NewBybitSpotPoller(bybitSpotAPI, bybitSpotRepo, nc, pool, cfg.PollInterval)
	bybitLinearPoller := poller.NewBybitLinearPoller(bybitLinearAPI, bybitLinearRepo, nc, cfg.PollInterval)
	bitgetSpotPoller := poller.NewBitgetSpotPoller(bitgetSpotAPI, bitgetSpotRepo, nc, pool, cfg.PollInterval)
	bitgetFuturesPoller := poller.NewBitgetFuturesPoller(bitgetFuturesAPI, bitgetFuturesRepo, nc, cfg.PollInterval)
	gateSpotPoller := poller.NewGateSpotPoller(gateSpotAPI, gateSpotRepo, nc, pool, cfg.PollInterval)
	gateFuturesPoller := poller.NewGateFuturesPoller(gateFuturesAPI, gateFuturesRepo, nc, cfg.PollInterval)
	asterSpotPoller := poller.NewAsterSpotPoller(asterSpotAPI, asterSpotRepo, nc, pool, cfg.PollInterval)
	asterFuturesPoller := poller.NewAsterFuturesPoller(asterFuturesAPI, asterFuturesRepo, nc, cfg.PollInterval)
	kucoinSpotPoller := poller.NewKucoinSpotPoller(kucoinSpotAPI, kucoinSpotRepo, nc, pool, cfg.PollInterval)
	kucoinFuturesPoller := poller.NewKucoinFuturesPoller(kucoinFuturesAPI, kucoinFuturesRepo, nc, cfg.PollInterval)
	hyperliquidFuturesPoller := poller.NewHyperliquidFuturesPoller(hyperliquidFuturesAPI, hyperliquidFuturesRepo, nc, cfg.PollInterval)
	okxSpotPoller := poller.NewOkxSpotPoller(okxSpotAPI, okxSpotRepo, nc, pool, cfg.PollInterval)
	okxSwapPoller := poller.NewOkxSwapPoller(okxSwapAPI, okxSwapRepo, nc, cfg.PollInterval)

	var pollersReady sync.WaitGroup
	pollersReady.Add(15)

	go binanceSpotPoller.Run(ctx, &pollersReady)
	go binanceFuturesPoller.Run(ctx, &pollersReady)
	go bybitSpotPoller.Run(ctx, &pollersReady)
	go bybitLinearPoller.Run(ctx, &pollersReady)
	go bitgetSpotPoller.Run(ctx, &pollersReady)
	go bitgetFuturesPoller.Run(ctx, &pollersReady)
	go gateSpotPoller.Run(ctx, &pollersReady)
	go gateFuturesPoller.Run(ctx, &pollersReady)
	go asterSpotPoller.Run(ctx, &pollersReady)
	go asterFuturesPoller.Run(ctx, &pollersReady)
	go kucoinSpotPoller.Run(ctx, &pollersReady)
	go kucoinFuturesPoller.Run(ctx, &pollersReady)
	go hyperliquidFuturesPoller.Run(ctx, &pollersReady)
	go okxSpotPoller.Run(ctx, &pollersReady)
	go okxSwapPoller.Run(ctx, &pollersReady)

	slog.Info("waiting for all pollers to complete first cycle")
	pollersReady.Wait()
	slog.Info("all pollers ready")

	providers := map[string]api.SymbolProvider{
		"binance:spot":        api.NewBinanceSpotProvider(binanceSpotRepo),
		"binance:futures":     api.NewBinanceFuturesProvider(binanceFuturesRepo),
		"bybit:spot":          api.NewBybitSpotProvider(bybitSpotRepo),
		"bybit:linear":        api.NewBybitLinearProvider(bybitLinearRepo),
		"bitget:spot":         api.NewBitgetSpotProvider(bitgetSpotRepo),
		"bitget:futures":      api.NewBitgetFuturesProvider(bitgetFuturesRepo),
		"gate:spot":           api.NewGateSpotProvider(gateSpotRepo),
		"gate:futures":        api.NewGateFuturesProvider(gateFuturesRepo),
		"aster:spot":          api.NewAsterSpotProvider(asterSpotRepo),
		"aster:futures":       api.NewAsterFuturesProvider(asterFuturesRepo),
		"kucoin:spot":         api.NewKucoinSpotProvider(kucoinSpotRepo),
		"kucoin:futures":      api.NewKucoinFuturesProvider(kucoinFuturesRepo),
		"hyperliquid:futures": api.NewHyperliquidFuturesProvider(hyperliquidFuturesRepo),
		"okx:spot":            api.NewOkxSpotProvider(okxSpotRepo),
		"okx:swap":            api.NewOkxSwapProvider(okxSwapRepo),
	}

	handler := api.NewHandler(providers, pool)
	mux := http.NewServeMux()
	handler.Register(mux)

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))

	server := &http.Server{
		Addr:         ":8080",
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	go func() {
		slog.Info("symbols http server starting", "addr", ":8080")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server error", "error", err)
		}
	}()

	slog.Info("symbols started")

	<-ctx.Done()
	slog.Info("symbols shutting down")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("http server shutdown error", "error", err)
	}
}
