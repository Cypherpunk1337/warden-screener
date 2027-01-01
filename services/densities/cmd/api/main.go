package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"warden/services/densities/internal/api"
	"warden/services/densities/internal/config"
	"warden/services/densities/internal/database"
	"warden/services/densities/internal/logutil"
	"warden/services/densities/internal/notifier"
	"warden/services/densities/internal/settingsync"
)

func main() {
	logger := logutil.NewLoggerFromEnv()
	slog.SetDefault(logger)

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		slog.Error("DATABASE_URL is required")
		os.Exit(1)
	}
	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		slog.Error("NATS_URL is required")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, databaseURL)
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	nc, err := nats.Connect(natsURL)
	if err != nil {
		slog.Error("failed to connect to nats", "error", err)
		os.Exit(1)
	}
	defer nc.Close()

	densityRepo := database.NewDensityRepo(pool)
	settingsTimeout, err := time.ParseDuration(os.Getenv("SETTINGS_REQUEST_TIMEOUT"))
	if err != nil || settingsTimeout <= 0 {
		slog.Error("SETTINGS_REQUEST_TIMEOUT must be a positive duration")
		os.Exit(1)
	}
	settingsRetry, err := time.ParseDuration(os.Getenv("SETTINGS_RETRY_INTERVAL"))
	if err != nil || settingsRetry <= 0 {
		slog.Error("SETTINGS_RETRY_INTERVAL must be a positive duration")
		os.Exit(1)
	}
	settingsResync, err := time.ParseDuration(os.Getenv("SETTINGS_RESYNC_INTERVAL"))
	if err != nil || settingsResync <= 0 {
		slog.Error("SETTINGS_RESYNC_INTERVAL must be a positive duration")
		os.Exit(1)
	}
	settingsPageLimit, err := strconv.Atoi(os.Getenv("SETTINGS_PAGE_LIMIT"))
	if err != nil || settingsPageLimit <= 0 {
		slog.Error("SETTINGS_PAGE_LIMIT must be a positive integer")
		os.Exit(1)
	}
	settingsURL := os.Getenv("SETTINGS_INTERNAL_URL")
	if settingsURL == "" {
		slog.Error("SETTINGS_INTERNAL_URL is required")
		os.Exit(1)
	}

	cache := notifier.NewCache()
	syncer := settingsync.NewSyncer(settingsync.NewClient(settingsURL, settingsTimeout, settingsPageLimit), cache, settingsRetry)
	settingsSub, err := syncer.Subscribe(nc)
	if err != nil {
		slog.Error("subscribe settings events failed", "error", err)
		os.Exit(1)
	}
	defer settingsSub.Unsubscribe()
	go func() {
		loaded, err := syncer.LoadWithRetry(ctx)
		if err != nil {
			return
		}
		slog.Info("density settings cache loaded", "users", loaded)
		syncer.Run(ctx, settingsResync)
	}()

	minDensityVolume, err := strconv.ParseFloat(os.Getenv("MIN_DENSITY_VOLUME"), 64)
	if err != nil || minDensityVolume <= 0 {
		slog.Error("MIN_DENSITY_VOLUME must be a positive number")
		os.Exit(1)
	}

	notifyTick, err := strconv.ParseFloat(os.Getenv("DENSITY_NOTIFY_TICK_SECONDS"), 64)
	if err != nil || notifyTick <= 0 {
		slog.Error("DENSITY_NOTIFY_TICK_SECONDS must be a positive number")
		os.Exit(1)
	}

	nf := notifier.NewNotifier(nc, cache)
	go nf.Run(ctx, time.Duration(notifyTick*float64(time.Second)))
	subs, err := nf.Subscribe()
	if err != nil {
		slog.Error("density notifier subscribe failed", "error", err)
		os.Exit(1)
	}
	defer func() {
		for _, sub := range subs {
			sub.Unsubscribe()
		}
	}()

	handler := api.NewHandler(densityRepo, minDensityVolume, config.ParseSymbolsMins(os.Getenv("SYMBOLS_MIN_VOLUME")), parseList(os.Getenv("IGNORED_BASE_ASSETS")))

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
		slog.Info("densities api starting", "addr", ":8080")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server error", "error", err)
		}
	}()

	<-ctx.Done()
	slog.Info("densities api shutting down")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("http server shutdown error", "error", err)
	}
}

func parseList(raw string) []string {
	result := []string{}
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		result = append(result, item)
	}
	return result
}
