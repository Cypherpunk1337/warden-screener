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

	"warden/services/alerts/internal/api"
	"warden/services/alerts/internal/config"
	"warden/services/alerts/internal/custom"
	"warden/services/alerts/internal/database"
	"warden/services/alerts/internal/telegram"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.APIFromEnv()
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

	alertsRepo := database.NewAlertsRepo(pool)
	trendAlertsRepo := database.NewTrendAlertsRepo(pool)
	customAlertsRepo := database.NewCustomAlertsRepo(pool)

	customLimits, err := custom.NewLimits(custom.LimitsConfig{
		Windows:       cfg.CustomAlertWindows,
		ConditionsMax: cfg.CustomAlertConditionsMax,
	})
	if err != nil {
		slog.Error("custom alert limits", "error", err)
		os.Exit(1)
	}

	recipient := telegram.NewRecipient(cfg.TelegramBotToken, cfg.TelegramChatID)

	handler := api.NewHandler(alertsRepo, trendAlertsRepo, customAlertsRepo, nc, api.Config{
		ListLimitMax:           cfg.ListLimitMax,
		TelegramConfigured:     recipient.Configured(),
		CustomLimits:           customLimits,
		CustomAlertNameMaxLen:  cfg.CustomAlertNameMaxLen,
		CustomAlertSymbolsMax:  cfg.CustomAlertSymbolsMax,
		CustomAlertCooldownMin: cfg.CustomAlertCooldownMinSec,
		CustomAlertMaxPerHour:  cfg.CustomAlertMaxPerHour,
	})

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	mux := http.NewServeMux()
	handler.Register(mux)
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))

	srv := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}

	go func() {
		slog.Info("alerts api listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("http server", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("http shutdown", "error", err)
	}

	slog.Info("alerts api stopped")
}
