package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"warden/services/alerts/internal/chartsend"
	"warden/services/alerts/internal/config"
	"warden/services/alerts/internal/custom"
	"warden/services/alerts/internal/database"
	"warden/services/alerts/internal/density"
	"warden/services/alerts/internal/impulse"
	"warden/services/alerts/internal/prefs"
	"warden/services/alerts/internal/settingsclient"
	"warden/services/alerts/internal/telegram"
	"warden/services/alerts/internal/twap"
	"warden/services/alerts/internal/uptick"
	"warden/services/alerts/internal/worker"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.WorkerFromEnv()
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("connect database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	nc, err := nats.Connect(cfg.NatsURL)
	if err != nil {
		slog.Error("connect nats", "error", err)
		os.Exit(1)
	}
	defer nc.Close()

	bot := telegram.NewBot(telegram.Config{
		Token:         cfg.TelegramBotToken,
		SendRetries:   cfg.TelegramSendRetryCount,
		SendBaseDelay: time.Duration(cfg.TelegramSendRetryBaseMS) * time.Millisecond,
	})
	recipient := telegram.NewRecipient(cfg.TelegramBotToken, cfg.TelegramChatID)

	charts, err := chartsend.New(bot, chartsend.Config{
		Interval:       cfg.ChartCandleInterval,
		Limit:          cfg.ChartCandleLimit,
		FetchTimeout:   cfg.ChartFetchTimeout,
		CacheTTL:       cfg.ChartCacheTTL,
		ErrorCooldown:  cfg.ChartErrorCooldown,
		MaxConcurrency: cfg.ChartMaxConcurrency,
		Hosts: chartsend.Hosts{
			BinanceFutures: cfg.BinanceFuturesRestURL,
			BinanceSpot:    cfg.BinanceSpotRestURL,
			Bybit:          cfg.BybitRestURL,
			Okx:            cfg.OkxRestURL,
			Gate:           cfg.GateRestURL,
			AsterFutures:   cfg.AsterFuturesRestURL,
			AsterSpot:      cfg.AsterSpotRestURL,
			Bitget:         cfg.BitgetRestURL,
			KucoinSpot:     cfg.KucoinSpotRestURL,
			KucoinFutures:  cfg.KucoinFuturesRestURL,
			Hyperliquid:    cfg.HyperliquidRestURL,
		},
	})
	if err != nil {
		slog.Error("chart sender config", "error", err)
		os.Exit(1)
	}

	repo := database.NewAlertsRepo(pool)
	trendRepo := database.NewTrendAlertsRepo(pool)
	customRepo := database.NewCustomAlertsRepo(pool)

	customLimits, err := custom.NewLimits(custom.LimitsConfig{
		Windows:       cfg.CustomAlertWindows,
		ConditionsMax: cfg.CustomAlertConditionsMax,
	})
	if err != nil {
		slog.Error("custom alert limits", "error", err)
		os.Exit(1)
	}

	if cfg.SettingsRequestTimeout <= 0 || cfg.SettingsRetryInterval <= 0 || cfg.SettingsResyncInterval <= 0 || cfg.SettingsPageLimit <= 0 {
		slog.Error("SETTINGS_REQUEST_TIMEOUT, SETTINGS_RETRY_INTERVAL, SETTINGS_RESYNC_INTERVAL and SETTINGS_PAGE_LIMIT must be positive")
		os.Exit(1)
	}
	prefsCache := prefs.NewCache()
	prefsSyncer := prefs.NewSyncer(settingsclient.New(cfg.SettingsInternalURL, cfg.SettingsRequestTimeout, cfg.SettingsPageLimit), prefsCache, cfg.SettingsRetryInterval)
	prefsSub, err := prefsSyncer.Subscribe(nc)
	if err != nil {
		slog.Error("subscribe settings events failed", "error", err)
		os.Exit(1)
	}
	defer prefsSub.Unsubscribe()
	go func() {
		if err := prefsSyncer.LoadWithRetry(ctx); err != nil {
			return
		}
		slog.Info("alert preferences loaded from settings", "users", prefsCache.Len())
		prefsSyncer.Run(ctx, cfg.SettingsResyncInterval)
	}()

	twapNotifier := twap.NewNotifier(nc, prefsCache, bot, recipient)
	twapSub, err := twapNotifier.Subscribe()
	if err != nil {
		slog.Error("twap notifier subscribe failed", "error", err)
		os.Exit(1)
	}
	defer twapSub.Unsubscribe()

	impulseNotifier := impulse.NewNotifier(nc, prefsCache, bot, recipient, charts)
	impulseSubs, err := impulseNotifier.Subscribe()
	if err != nil {
		slog.Error("impulse notifier subscribe failed", "error", err)
		os.Exit(1)
	}
	defer func() {
		for _, sub := range impulseSubs {
			sub.Unsubscribe()
		}
	}()

	densityNotifier := density.NewNotifier(nc, prefsCache, bot, recipient, charts)
	densitySub, err := densityNotifier.Subscribe()
	if err != nil {
		slog.Error("density notifier subscribe failed", "error", err)
		os.Exit(1)
	}
	defer densitySub.Unsubscribe()

	uptickNotifier := uptick.NewNotifier(nc, prefsCache, bot, recipient, charts)
	uptickSub, err := uptickNotifier.Subscribe()
	if err != nil {
		slog.Error("uptick notifier subscribe failed", "error", err)
		os.Exit(1)
	}
	defer uptickSub.Unsubscribe()

	if cfg.WindowDemandSeconds <= 0 {
		slog.Error("WINDOW_DEMAND_SECONDS must be positive")
		os.Exit(1)
	}
	customEngine := custom.NewEngine(customRepo, nc, custom.NewNotifier(bot, recipient, charts), customLimits,
		cfg.CustomAlertMaxPerHour, time.Duration(cfg.WindowDemandSeconds*float64(time.Second)))
	go func() {
		if err := customEngine.Run(ctx); err != nil {
			slog.Error("custom alerts engine", "error", err)
		}
	}()

	mgr := worker.NewManager(
		repo,
		trendRepo,
		prefsCache,
		nc,
		bot,
		recipient,
		cfg.BinanceFuturesWsURL,
		cfg.BybitLinearWsURL,
		cfg.OkxSwapWsURL,
		cfg.BinanceSpotWsURL,
		cfg.BybitSpotWsURL,
		cfg.OkxSpotWsURL,
		cfg.GateFuturesWsURL,
		cfg.GateSpotWsURL,
		cfg.AsterFuturesWsURL,
		cfg.AsterSpotWsURL,
		cfg.SymbolsPerConnection,
		cfg.BitgetWsURL,
		cfg.BitgetSymbolsPerConnection,
		cfg.KucoinSpotWsURL,
		cfg.KucoinFuturesWsURL,
		cfg.KucoinSymbolsPerConnection,
		cfg.HyperliquidWsURL,
		cfg.HyperliquidSymbolsPerConnection,
		charts,
	)

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	metricsMux := http.NewServeMux()
	metricsMux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	metricsSrv := &http.Server{Addr: ":8080", Handler: metricsMux}
	go func() {
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("metrics http server", "error", err)
		}
	}()
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = metricsSrv.Shutdown(shutdownCtx)
	}()

	slog.Info("alerts worker started")

	if err := mgr.Run(ctx); err != nil {
		slog.Error("worker run", "error", err)
		os.Exit(1)
	}

	slog.Info("alerts worker stopped")
}
