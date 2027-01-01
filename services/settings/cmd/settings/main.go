package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"warden/services/settings/internal/api"
	"warden/services/settings/internal/config"
	"warden/services/settings/internal/database"
	"warden/services/settings/internal/events"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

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

	settingsRepo := database.NewSettingsRepo(pool, cfg.HistoryInterval, cfg.HistoryLimit, cfg.DocMaxBytes)
	drawingsRepo := database.NewDrawingsRepo(pool)
	publisher := events.NewPublisher(nc)

	h := api.NewHandler(settingsRepo, drawingsRepo, publisher, api.Options{
		DrawingMaxBytes:    cfg.DrawingMaxBytes,
		DrawingsMaxPerUser: cfg.DrawingsMaxPerUser,
		InternalPageLimit:  cfg.InternalPageLimit,
		WriteRatePerMinute: cfg.WriteRatePerMinute,
		WriteBurst:         cfg.WriteBurst,
		RateLimiterTTL:     cfg.RateLimiterTTL,
	})
	go h.Run(ctx)

	mux := http.NewServeMux()
	h.Register(mux)

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))

	server := &http.Server{
		Addr:         cfg.HTTPAddr,
		Handler:      http.MaxBytesHandler(mux, cfg.RequestBodyMaxBytes),
		ReadTimeout:  cfg.HTTPReadTimeout,
		WriteTimeout: cfg.HTTPWriteTimeout,
		IdleTimeout:  cfg.HTTPIdleTimeout,
	}

	go func() {
		slog.Info("settings service starting", "addr", cfg.HTTPAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server error", "error", err)
		}
	}()

	<-ctx.Done()
	slog.Info("settings service shutting down")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("http server shutdown error", "error", err)
	}
}
