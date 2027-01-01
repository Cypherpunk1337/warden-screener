package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync/atomic"

	"github.com/nats-io/nats.go"
	"warden/services/algo-detector/internal/config"
	"warden/services/algo-detector/internal/symbols"
)

type symbolSync interface {
	InitialLoad(ctx context.Context) error
	Subscribe(nc *nats.Conn) (*nats.Subscription, error)
	OnChange() <-chan symbols.SymbolChange
}

type streamManager interface {
	symbolManager
	Run(ctx context.Context, symbols []string)
}

func validate(cfg config.Config) error {
	switch {
	case cfg.MergeWindowMs <= 0:
		return errors.New("ALGO_MERGE_WINDOW_MS must be positive")
	case cfg.MergeFlushMs <= 0:
		return errors.New("ALGO_MERGE_FLUSH_MS must be positive")
	case cfg.SweepIntervalMs <= 0:
		return errors.New("ALGO_SWEEP_INTERVAL_MS must be positive")
	case cfg.DBFlushMs <= 0:
		return errors.New("ALGO_DB_FLUSH_MS must be positive")
	case cfg.RetentionHours <= 0:
		return errors.New("ALGO_RETENTION_HOURS must be positive")
	case cfg.VolumeTolerance <= 0:
		return errors.New("ALGO_P_VOLUME_TOLERANCE must be positive")
	case cfg.MaxCV <= 0:
		return errors.New("ALGO_P_MAX_CV must be positive")
	case cfg.MinPrints < 3:
		return errors.New("ALGO_P_MIN_PRINTS must be at least 3")
	case cfg.MinIntervalSec <= 0:
		return errors.New("ALGO_P_MIN_INTERVAL_SEC must be positive")
	case cfg.MaxIntervalSec <= cfg.MinIntervalSec:
		return errors.New("ALGO_P_MAX_INTERVAL_SEC must be greater than ALGO_P_MIN_INTERVAL_SEC")
	case cfg.MinPrintNotional <= 0:
		return errors.New("ALGO_P_MIN_PRINT_NOTIONAL must be positive")
	case cfg.FinishFactor <= 1:
		return errors.New("ALGO_P_FINISH_FACTOR must be greater than 1")
	case cfg.MaxSkippedTicks < 0:
		return errors.New("ALGO_P_MAX_SKIPPED_TICKS must be zero or positive")
	case cfg.StatsWindow < 2:
		return errors.New("ALGO_P_STATS_WINDOW must be at least 2")
	case cfg.MaxPrintsStored < cfg.MinPrints:
		return errors.New("ALGO_P_MAX_PRINTS_STORED must be at least ALGO_P_MIN_PRINTS")
	case cfg.MaxCandidatesPerKey <= 0:
		return errors.New("ALGO_P_MAX_CANDIDATES_PER_KEY must be positive")
	case cfg.MaxIntervalDeviation <= 0:
		return errors.New("ALGO_P_MAX_INTERVAL_DEVIATION must be positive")
	case cfg.SymbolsPerConnection <= 0:
		return errors.New("SYMBOLS_PER_CONNECTION must be positive")
	}
	return nil
}

func loadSymbols(ctx context.Context, nc *nats.Conn, sync symbolSync, store *symbols.Store) []string {
	if err := sync.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := sync.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	names := store.GetTrading()
	slog.Info("loaded symbols", "count", len(names))
	return names
}

func start(ctx context.Context, cfg config.Config, sm streamManager, changes <-chan symbols.SymbolChange, symbolNames []string, ready *atomic.Bool) {
	go handleChanges(ctx, changes, sm)

	ready.Store(true)
	slog.Info("algo-detector started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}
