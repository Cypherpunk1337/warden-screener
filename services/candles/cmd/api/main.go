package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"warden/internal/liveproxy"
	"warden/services/candles/internal/api"
	"warden/services/candles/internal/binance"
	"warden/services/candles/internal/config"
	"warden/services/candles/internal/database"
	"warden/services/candles/internal/kucoin"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	cfg, err := config.APIFromEnv()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	if err := validateConfig(cfg); err != nil {
		slog.Error("invalid config", "error", err)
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

	proxies := splitCSV(liveproxy.Filter(ctx, cfg.BinanceProxies, cfg.BinancePingURL, time.Duration(cfg.BinanceHTTPTimeoutSec)*time.Second))
	proxyClient, err := binance.NewProxyClient(
		time.Duration(cfg.BinanceHTTPTimeoutSec)*time.Second,
		time.Duration(cfg.BinanceRequestIntervalMs)*time.Millisecond,
		proxies,
	)
	if err != nil {
		slog.Error("failed to init binance proxy client", "error", err)
		os.Exit(1)
	}
	slog.Info("binance proxy pool ready", "size", proxyClient.PoolSize())

	cache, err := binance.NewCache(ctx, binance.CacheConfig{
		URL:              cfg.RedisURL,
		FreshTTL:         time.Duration(cfg.CacheFreshTTLSec) * time.Second,
		ImmutableTTL:     time.Duration(cfg.CacheImmutableTTLSec) * time.Second,
		FreshThresholdMs: cfg.CacheFreshThresholdMs,
		PingTimeout:      2 * time.Second,
		OpTimeout:        500 * time.Millisecond,
	})
	if err != nil {
		slog.Warn("binance cache disabled (redis unavailable)", "error", err)
		cache = nil
	} else {
		slog.Info("binance cache ready", "url", cfg.RedisURL)
		defer cache.Close()
	}

	binanceSvc := binance.NewService(proxyClient, binance.ServiceConfig{
		AggTradesURL:            cfg.BinanceAggTradesURL,
		PingURL:                 cfg.BinancePingURL,
		WeightLimitPerMin:       cfg.BinanceWeightLimitPerMin,
		WeightSafetyRatio:       cfg.BinanceWeightSafetyRatio,
		SoftCooldown:            time.Duration(cfg.BinanceSoftCooldownSec) * time.Second,
		HardCooldown:            time.Duration(cfg.BinanceHardCooldownSec) * time.Second,
		SlowProxyCooldown:       time.Duration(cfg.BinanceSlowProxyCooldownSec) * time.Second,
		KeepAliveInterval:       time.Duration(cfg.BinanceKeepAliveIntervalSec) * time.Second,
		MaxWait:                 time.Duration(cfg.BinanceMaxWaitMs) * time.Millisecond,
		HedgeAfter:              time.Duration(cfg.BinanceHedgeAfterMs) * time.Millisecond,
		MaxWindowMs:             cfg.BinanceMaxWindowMs,
		SubwindowMs:             cfg.BinanceSubwindowMs,
		MaxParallel:             cfg.BinanceMaxParallel,
		MaxRequestsPerSubwindow: cfg.BinanceMaxRequestsPerSubwindow,
		MaxRetriesPerRequest:    cfg.BinanceMaxRetriesPerRequest,
	}, cache)

	binanceSvc.WarmUp(ctx)
	binanceSvc.StartKeepAlive(ctx)

	kucoinSvc := kucoin.NewService(cfg.KucoinSpotBaseURL, cfg.KucoinFuturesBaseURL, time.Duration(cfg.KucoinHTTPTimeoutSec)*time.Second)

	handler := api.NewHandler(pool)
	binanceHandler := api.NewBinanceHandler(binanceSvc)
	kucoinHandler := api.NewKucoinHandler(kucoinSvc)

	apiMux := http.NewServeMux()
	handler.Register(apiMux)
	binanceHandler.Register(apiMux)
	kucoinHandler.Register(apiMux)

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	mux.Handle("/", api.GzipMiddleware(apiMux))

	server := &http.Server{
		Addr:         ":8080",
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	go func() {
		slog.Info("candles api starting", "addr", ":8080")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server error", "error", err)
		}
	}()

	<-ctx.Done()
	slog.Info("candles api shutting down")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("http server shutdown error", "error", err)
	}
}

func validateConfig(cfg config.APIConfig) error {
	required := []struct {
		name string
		ok   bool
	}{
		{"DATABASE_URL", cfg.DatabaseURL != ""},
		{"BINANCE_AGGTRADES_URL", cfg.BinanceAggTradesURL != ""},
		{"BINANCE_HTTP_TIMEOUT_SEC", cfg.BinanceHTTPTimeoutSec > 0},
		{"BINANCE_WEIGHT_LIMIT_PER_MIN", cfg.BinanceWeightLimitPerMin > 0},
		{"BINANCE_WEIGHT_SAFETY_RATIO", cfg.BinanceWeightSafetyRatio > 0 && cfg.BinanceWeightSafetyRatio <= 1},
		{"BINANCE_SOFT_COOLDOWN_SEC", cfg.BinanceSoftCooldownSec > 0},
		{"BINANCE_HARD_COOLDOWN_SEC", cfg.BinanceHardCooldownSec > 0},
		{"BINANCE_SLOW_PROXY_COOLDOWN_SEC", cfg.BinanceSlowProxyCooldownSec > 0},
		{"BINANCE_MAX_RETRIES_PER_REQUEST", cfg.BinanceMaxRetriesPerRequest > 0},
		{"BINANCE_PING_URL", cfg.BinancePingURL != ""},
		{"BINANCE_KEEPALIVE_INTERVAL_SEC", cfg.BinanceKeepAliveIntervalSec > 0},
		{"BINANCE_HEDGE_AFTER_MS", cfg.BinanceHedgeAfterMs > 0},
		{"REDIS_URL", cfg.RedisURL != ""},
		{"BINANCE_CACHE_FRESH_TTL_SEC", cfg.CacheFreshTTLSec > 0},
		{"BINANCE_CACHE_IMMUTABLE_TTL_SEC", cfg.CacheImmutableTTLSec > 0},
		{"BINANCE_CACHE_FRESH_THRESHOLD_MS", cfg.CacheFreshThresholdMs > 0},
		{"BINANCE_MAX_WINDOW_MS", cfg.BinanceMaxWindowMs > 0},
		{"BINANCE_SUBWINDOW_MS", cfg.BinanceSubwindowMs > 0},
		{"BINANCE_MAX_PARALLEL", cfg.BinanceMaxParallel > 0},
		{"BINANCE_MAX_REQUESTS_PER_SUBWINDOW", cfg.BinanceMaxRequestsPerSubwindow > 0},
		{"KUCOIN_SPOT_BASE_URL", cfg.KucoinSpotBaseURL != ""},
		{"KUCOIN_FUTURES_BASE_URL", cfg.KucoinFuturesBaseURL != ""},
		{"KUCOIN_HTTP_TIMEOUT_SEC", cfg.KucoinHTTPTimeoutSec > 0},
	}
	for _, r := range required {
		if !r.ok {
			return fmtErr(r.name)
		}
	}
	return nil
}

func fmtErr(name string) error {
	return &missingEnvError{name: name}
}

type missingEnvError struct{ name string }

func (e *missingEnvError) Error() string { return "required env missing or invalid: " + e.name }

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
