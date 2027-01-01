package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	asterFutures "warden/exchange-clients/aster/futures"
	asterSpot "warden/exchange-clients/aster/spot"
	binanceFutures "warden/exchange-clients/binance/futures"
	binanceSpot "warden/exchange-clients/binance/spot"
	exchConfig "warden/exchange-clients/config"

	kucoinFutures "warden/exchange-clients/kucoin/futures"
	kucoinSpot "warden/exchange-clients/kucoin/spot"
	"warden/services/densities/internal/config"
	"warden/services/densities/internal/database"
	"warden/services/densities/internal/density"
	"warden/services/densities/internal/logutil"
	"warden/services/densities/internal/orderbook"
	symbolsync "warden/services/densities/internal/sync"
	"warden/services/densities/internal/trades"
)

func main() {
	logger := logutil.NewLoggerFromEnv()
	slog.SetDefault(logger)

	cfg, err := config.FromEnv()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	if cfg.BookBufferLimit < 1 {
		slog.Error("BOOK_BUFFER_LIMIT must be positive")
		os.Exit(1)
	}
	if cfg.SnapshotRetrySeconds <= 0 {
		slog.Error("SNAPSHOT_RETRY_SECONDS must be positive")
		os.Exit(1)
	}
	if cfg.SnapshotIntervalMs <= 0 {
		slog.Error("SNAPSHOT_INTERVAL_MS must be positive")
		os.Exit(1)
	}
	snapshotInterval := time.Duration(cfg.SnapshotIntervalMs) * time.Millisecond
	snapshotRetry := time.Duration(cfg.SnapshotRetrySeconds * float64(time.Second))
	if cfg.DensityFlushSeconds <= 0 {
		slog.Error("DENSITY_FLUSH_SECONDS must be positive")
		os.Exit(1)
	}
	if cfg.DensitySmallRatio <= 0 || cfg.DensityMediumRatio <= cfg.DensitySmallRatio || cfg.DensityLargeRatio <= cfg.DensityMediumRatio {
		slog.Error("DENSITY_SMALL_RATIO < DENSITY_MEDIUM_RATIO < DENSITY_LARGE_RATIO must hold and be positive")
		os.Exit(1)
	}
	if cfg.DensityUpdateMinChangePct < 0 {
		slog.Error("DENSITY_UPDATE_MIN_CHANGE_PERCENT must not be negative")
		os.Exit(1)
	}
	if cfg.DensityExitFactor <= 0 || cfg.DensityExitFactor > 1 {
		slog.Error("DENSITY_EXIT_FACTOR must be in (0, 1]")
		os.Exit(1)
	}
	if cfg.DensityClusterLevelRatio <= 0 || cfg.DensityClusterMaxGapBps <= 0 || cfg.DensityClusterMaxGapTicks <= 0 || cfg.DensityClusterMinLevels < 2 ||
		cfg.DensityClusterMaxShare <= 0 || cfg.DensityClusterMaxShare > 1 || cfg.DensityClusterMaxDistance <= 0 || cfg.DensityClusterIntervalSec <= 0 {
		slog.Error("DENSITY_CLUSTER_* must be positive, DENSITY_CLUSTER_MIN_LEVELS >= 2, DENSITY_CLUSTER_MAX_SHARE in (0, 1]")
		os.Exit(1)
	}
	if cfg.MinDensityVolume <= 0 {
		slog.Error("MIN_DENSITY_VOLUME must be positive")
		os.Exit(1)
	}
	if cfg.DensityMaxDistance <= 0 || cfg.DensityDistanceUpdateStep <= 0 {
		slog.Error("DENSITY_MAX_DISTANCE_PERCENT and DENSITY_DISTANCE_UPDATE_STEP_PERCENT must be positive")
		os.Exit(1)
	}
	if cfg.DensityAvgRangePercent <= 0 || cfg.DensityBaselineIntervalSec <= 0 || cfg.DensityDustFraction < 0 {
		slog.Error("DENSITY_AVG_RANGE_PERCENT and DENSITY_BASELINE_INTERVAL_SECONDS must be positive, DENSITY_DUST_FRACTION non-negative")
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

	densityRepo := database.NewDensityRepo(pool)

	httpClient := &http.Client{Timeout: 30 * time.Second}

	ignoredBaseAssets := parseList(cfg.IgnoredBaseAssets)
	ignoredSet := toSet(ignoredBaseAssets)

	detector := density.NewDetector(density.DetectorConfig{
		MinNotional:        cfg.DensityMinNotional,
		LegacyMinVolume:    cfg.MinDensityVolume,
		LegacySymbolsMins:  config.ParseSymbolsMins(cfg.SymbolsMinVolume),
		SmallRatio:         cfg.DensitySmallRatio,
		MediumRatio:        cfg.DensityMediumRatio,
		LargeRatio:         cfg.DensityLargeRatio,
		ExitFactor:         cfg.DensityExitFactor,
		UpdateMinChangePct: cfg.DensityUpdateMinChangePct,
		MaxDistancePercent: cfg.DensityMaxDistance,
		Clusters: density.ClusterTrackerConfig{
			Cluster: density.ClusterConfig{
				LevelRatio:  cfg.DensityClusterLevelRatio,
				MaxGapBps:   cfg.DensityClusterMaxGapBps,
				MaxGapTicks: cfg.DensityClusterMaxGapTicks,
				MinLevels:   cfg.DensityClusterMinLevels,
				MaxDistance: cfg.DensityClusterMaxDistance,
			},
			MaxShare: cfg.DensityClusterMaxShare,
		},
		IgnoredBaseAssets:    ignoredSet,
		ContinuitySeconds:    cfg.ContinuitySeconds,
		ErosionEatenFraction: cfg.ErosionEatenFraction,
		ErosionWindowSeconds: cfg.ErosionWindowSeconds,
	})

	var (
		symbolNames  []string
		runner       *density.Runner
		tradeChanges <-chan symbolsync.SymbolChange
		tradesMgr    interface {
			Run(ctx context.Context, symbols []string)
			AddSymbol(ctx context.Context, symbol string)
			RemoveSymbol(symbol string)
		}
		obm interface {
			orderbook.BookViewProvider
			Run(ctx context.Context, symbols []string)
		}
	)

	tradesWsURL := cfg.WsURL
	if cfg.TradesWsURL != "" {
		tradesWsURL = cfg.TradesWsURL
	}

	key := cfg.Exchange + ":" + cfg.MarketType
	switch key {
	case "binance:spot":
		repo := database.NewBinanceSymbolRepo(pool, "spot")
		ss := symbolsync.NewBinanceSync(cfg.SymbolsAPIURL, "spot", true, repo)
		ss.InitialLoad(ctx)
		if _, err := ss.Subscribe(nc); err != nil {
			slog.Error("failed to subscribe to symbol events", "error", err)
			os.Exit(1)
		}
		syms, err := repo.GetTrading(ctx, ignoredBaseAssets)
		if err != nil {
			slog.Error("failed to get trading symbols", "error", err)
			os.Exit(1)
		}
		symbolNames = make([]string, len(syms))
		for i, s := range syms {
			symbolNames[i] = strings.ToLower(s.Symbol)
		}
		api := binanceSpot.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.BaseURL}, httpClient)
		runner = density.NewRunner(ctx, detector, nil, densityRepo, nc, "binance", "spot", ss.OnChange())
		for _, s := range syms {
			runner.SetBaseAsset(s.Symbol, s.BaseAsset)
		}
		obm = orderbook.NewBinanceSpotManager(cfg.WsURL, cfg.DepthLimit, cfg.SymbolsPerConnection, api, ss.OnChange(), runner.OnBookDelta, cfg.BookBufferLimit, snapshotRetry, snapshotInterval)
		tradesMgr = trades.NewBinanceSpotStreamManager(tradesWsURL, cfg.SymbolsPerConnection, makeTradeHandler(runner))
		if cfg.ErosionEatenFraction > 0 {
			tradeChanges = ss.OnChange()
		}

	case "binance:futures":
		repo := database.NewBinanceSymbolRepo(pool, "futures")
		ss := symbolsync.NewBinanceSync(cfg.SymbolsAPIURL, "futures", false, repo)
		ss.InitialLoad(ctx)
		if _, err := ss.Subscribe(nc); err != nil {
			slog.Error("failed to subscribe to symbol events", "error", err)
			os.Exit(1)
		}
		syms, err := repo.GetTrading(ctx, ignoredBaseAssets)
		if err != nil {
			slog.Error("failed to get trading symbols", "error", err)
			os.Exit(1)
		}
		symbolNames = make([]string, len(syms))
		for i, s := range syms {
			symbolNames[i] = strings.ToLower(s.Symbol)
		}
		api := binanceFutures.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.BaseURL}, httpClient)
		runner = density.NewRunner(ctx, detector, nil, densityRepo, nc, "binance", "futures", ss.OnChange())
		for _, s := range syms {
			runner.SetBaseAsset(s.Symbol, s.BaseAsset)
		}
		obm = orderbook.NewBinanceFuturesManager(cfg.WsURL, cfg.DepthLimit, cfg.SymbolsPerConnection, api, ss.OnChange(), runner.OnBookDelta, cfg.BookBufferLimit, snapshotRetry, snapshotInterval)
		tradesMgr = trades.NewBinanceFuturesStreamManager(tradesWsURL, cfg.SymbolsPerConnection, makeTradeHandler(runner))
		if cfg.ErosionEatenFraction > 0 {
			tradeChanges = ss.OnChange()
		}

	case "bybit:spot":
		repo := database.NewBybitSymbolRepo(pool, "spot")
		ss := symbolsync.NewBybitSync(cfg.SymbolsAPIURL, "spot", true, repo)
		ss.InitialLoad(ctx)
		if _, err := ss.Subscribe(nc); err != nil {
			slog.Error("failed to subscribe to symbol events", "error", err)
			os.Exit(1)
		}
		syms, err := repo.GetTrading(ctx, ignoredBaseAssets)
		if err != nil {
			slog.Error("failed to get trading symbols", "error", err)
			os.Exit(1)
		}
		symbolNames = make([]string, len(syms))
		for i, s := range syms {
			symbolNames[i] = strings.ToLower(s.Symbol)
		}
		runner = density.NewRunner(ctx, detector, nil, densityRepo, nc, "bybit", "spot", ss.OnChange())
		for _, s := range syms {
			runner.SetBaseAsset(s.Symbol, s.BaseAsset)
		}
		obm = orderbook.NewBybitSpotManager(cfg.WsURL, cfg.DepthLimit, ss.OnChange(), runner.OnBookDelta)
		tradesMgr = trades.NewBybitSpotStreamManager(tradesWsURL, cfg.SymbolsPerConnection, makeTradeHandler(runner))
		if cfg.ErosionEatenFraction > 0 {
			tradeChanges = ss.OnChange()
		}

	case "bybit:linear":
		repo := database.NewBybitSymbolRepo(pool, "linear")
		ss := symbolsync.NewBybitSync(cfg.SymbolsAPIURL, "linear", false, repo)
		ss.InitialLoad(ctx)
		if _, err := ss.Subscribe(nc); err != nil {
			slog.Error("failed to subscribe to symbol events", "error", err)
			os.Exit(1)
		}
		syms, err := repo.GetTrading(ctx, ignoredBaseAssets)
		if err != nil {
			slog.Error("failed to get trading symbols", "error", err)
			os.Exit(1)
		}
		symbolNames = make([]string, len(syms))
		for i, s := range syms {
			symbolNames[i] = strings.ToLower(s.Symbol)
		}
		runner = density.NewRunner(ctx, detector, nil, densityRepo, nc, "bybit", "linear", ss.OnChange())
		for _, s := range syms {
			runner.SetBaseAsset(s.Symbol, s.BaseAsset)
		}
		obm = orderbook.NewBybitLinearManager(cfg.WsURL, cfg.DepthLimit, ss.OnChange(), runner.OnBookDelta)
		tradesMgr = trades.NewBybitLinearStreamManager(tradesWsURL, cfg.SymbolsPerConnection, makeTradeHandler(runner))
		if cfg.ErosionEatenFraction > 0 {
			tradeChanges = ss.OnChange()
		}

	case "bitget:spot":
		repo := database.NewBitgetSymbolRepo(pool, "spot")
		ss := symbolsync.NewBitgetSync(cfg.SymbolsAPIURL, "spot", true, repo)
		ss.InitialLoad(ctx)
		if _, err := ss.Subscribe(nc); err != nil {
			slog.Error("failed to subscribe to symbol events", "error", err)
			os.Exit(1)
		}
		syms, err := repo.GetTrading(ctx, ignoredBaseAssets)
		if err != nil {
			slog.Error("failed to get trading symbols", "error", err)
			os.Exit(1)
		}
		symbolNames = make([]string, len(syms))
		for i, s := range syms {
			symbolNames[i] = strings.ToLower(s.Symbol)
		}
		runner = density.NewRunner(ctx, detector, nil, densityRepo, nc, "bitget", "spot", ss.OnChange())
		for _, s := range syms {
			runner.SetBaseAsset(s.Symbol, s.BaseAsset)
		}
		obm = orderbook.NewBitgetSpotManager(cfg.WsURL, ss.OnChange(), runner.OnBookDelta)
		tradesMgr = trades.NewBitgetSpotStreamManager(tradesWsURL, cfg.SymbolsPerConnection, makeTradeHandler(runner))
		if cfg.ErosionEatenFraction > 0 {
			tradeChanges = ss.OnChange()
		}

	case "bitget:futures":
		repo := database.NewBitgetSymbolRepo(pool, "futures")
		ss := symbolsync.NewBitgetSync(cfg.SymbolsAPIURL, "futures", false, repo)
		ss.InitialLoad(ctx)
		if _, err := ss.Subscribe(nc); err != nil {
			slog.Error("failed to subscribe to symbol events", "error", err)
			os.Exit(1)
		}
		syms, err := repo.GetTrading(ctx, ignoredBaseAssets)
		if err != nil {
			slog.Error("failed to get trading symbols", "error", err)
			os.Exit(1)
		}
		symbolNames = make([]string, len(syms))
		for i, s := range syms {
			symbolNames[i] = strings.ToLower(s.Symbol)
		}
		runner = density.NewRunner(ctx, detector, nil, densityRepo, nc, "bitget", "futures", ss.OnChange())
		for _, s := range syms {
			runner.SetBaseAsset(s.Symbol, s.BaseAsset)
		}
		obm = orderbook.NewBitgetFuturesManager(cfg.WsURL, ss.OnChange(), runner.OnBookDelta)
		tradesMgr = trades.NewBitgetFuturesStreamManager(tradesWsURL, cfg.SymbolsPerConnection, makeTradeHandler(runner))
		if cfg.ErosionEatenFraction > 0 {
			tradeChanges = ss.OnChange()
		}

	case "gate:spot":
		repo := database.NewGateSpotSymbolRepo(pool)
		ss := symbolsync.NewGateSpotSync(cfg.SymbolsAPIURL, true, repo)
		ss.InitialLoad(ctx)
		if _, err := ss.Subscribe(nc); err != nil {
			slog.Error("failed to subscribe to symbol events", "error", err)
			os.Exit(1)
		}
		syms, err := repo.GetTrading(ctx, ignoredBaseAssets)
		if err != nil {
			slog.Error("failed to get trading symbols", "error", err)
			os.Exit(1)
		}
		symbolNames = make([]string, len(syms))
		for i, s := range syms {
			symbolNames[i] = strings.ToLower(s.Symbol)
		}
		runner = density.NewRunner(ctx, detector, nil, densityRepo, nc, "gate", "spot", ss.OnChange())
		for _, s := range syms {
			runner.SetBaseAsset(s.Symbol, s.BaseAsset)
		}
		obm = orderbook.NewGateSpotManager(cfg.WsURL, cfg.DepthLimit, ss.OnChange(), runner.OnBookDelta)
		tradesMgr = trades.NewGateSpotStreamManager(tradesWsURL, cfg.SymbolsPerConnection, makeTradeHandler(runner))
		if cfg.ErosionEatenFraction > 0 {
			tradeChanges = ss.OnChange()
		}

	case "gate:futures":
		repo := database.NewGateFuturesSymbolRepo(pool)
		ss := symbolsync.NewGateFuturesSync(cfg.SymbolsAPIURL, repo)
		ss.InitialLoad(ctx)
		if _, err := ss.Subscribe(nc); err != nil {
			slog.Error("failed to subscribe to symbol events", "error", err)
			os.Exit(1)
		}
		syms, err := repo.GetTrading(ctx, ignoredBaseAssets)
		if err != nil {
			slog.Error("failed to get trading symbols", "error", err)
			os.Exit(1)
		}
		symbolNames = make([]string, len(syms))
		multipliers := make(map[string]float64, len(syms))
		for i, s := range syms {
			symbolNames[i] = strings.ToLower(s.Symbol)
			m, err := strconv.ParseFloat(s.QuantoMultiplier, 64)
			if err == nil && m > 0 {
				multipliers[s.Symbol] = m
			}
		}
		slog.Info("loaded gate futures multipliers", "count", len(multipliers))
		runner = density.NewRunner(ctx, detector, nil, densityRepo, nc, "gate", "futures", ss.OnChange())
		for _, s := range syms {
			runner.SetBaseAsset(s.Symbol, s.BaseAsset)
		}
		obm = orderbook.NewGateFuturesManager(cfg.WsURL, cfg.DepthLimit, multipliers, ss.OnOrderbookChange(), runner.OnBookDelta)
		tradesMgr = trades.NewGateFuturesStreamManager(tradesWsURL, cfg.SymbolsPerConnection, snapshotMultipliers(multipliers), makeTradeHandler(runner))
		if cfg.ErosionEatenFraction > 0 {
			tradeChanges = ss.OnChange()
		}

	case "aster:spot":
		repo := database.NewAsterSymbolRepo(pool, "spot")
		ss := symbolsync.NewAsterSync(cfg.SymbolsAPIURL, "spot", true, repo)
		ss.InitialLoad(ctx)
		if _, err := ss.Subscribe(nc); err != nil {
			slog.Error("failed to subscribe to symbol events", "error", err)
			os.Exit(1)
		}
		syms, err := repo.GetTrading(ctx, ignoredBaseAssets)
		if err != nil {
			slog.Error("failed to get trading symbols", "error", err)
			os.Exit(1)
		}
		symbolNames = make([]string, len(syms))
		for i, s := range syms {
			symbolNames[i] = strings.ToLower(s.Symbol)
		}
		api := asterSpot.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.BaseURL}, httpClient)
		runner = density.NewRunner(ctx, detector, nil, densityRepo, nc, "aster", "spot", ss.OnChange())
		for _, s := range syms {
			runner.SetBaseAsset(s.Symbol, s.BaseAsset)
		}
		obm = orderbook.NewAsterSpotManager(cfg.WsURL, cfg.DepthLimit, api, ss.OnChange(), runner.OnBookDelta, cfg.BookBufferLimit, snapshotRetry, snapshotInterval)
		tradesMgr = trades.NewAsterSpotStreamManager(tradesWsURL, cfg.SymbolsPerConnection, makeTradeHandler(runner))
		if cfg.ErosionEatenFraction > 0 {
			tradeChanges = ss.OnChange()
		}

	case "aster:futures":
		repo := database.NewAsterSymbolRepo(pool, "futures")
		ss := symbolsync.NewAsterSync(cfg.SymbolsAPIURL, "futures", false, repo)
		ss.InitialLoad(ctx)
		if _, err := ss.Subscribe(nc); err != nil {
			slog.Error("failed to subscribe to symbol events", "error", err)
			os.Exit(1)
		}
		syms, err := repo.GetTrading(ctx, ignoredBaseAssets)
		if err != nil {
			slog.Error("failed to get trading symbols", "error", err)
			os.Exit(1)
		}
		symbolNames = make([]string, len(syms))
		for i, s := range syms {
			symbolNames[i] = strings.ToLower(s.Symbol)
		}
		api := asterFutures.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.BaseURL}, httpClient)
		runner = density.NewRunner(ctx, detector, nil, densityRepo, nc, "aster", "futures", ss.OnChange())
		for _, s := range syms {
			runner.SetBaseAsset(s.Symbol, s.BaseAsset)
		}
		obm = orderbook.NewAsterFuturesManager(cfg.WsURL, cfg.DepthLimit, cfg.SymbolsPerConnection, api, ss.OnChange(), runner.OnBookDelta, cfg.BookBufferLimit, snapshotRetry, snapshotInterval)
		tradesMgr = trades.NewAsterFuturesStreamManager(tradesWsURL, cfg.SymbolsPerConnection, makeTradeHandler(runner))
		if cfg.ErosionEatenFraction > 0 {
			tradeChanges = ss.OnChange()
		}

	case "kucoin:spot":
		repo := database.NewKucoinSpotSymbolRepo(pool)
		ss := symbolsync.NewKucoinSpotSync(cfg.SymbolsAPIURL, true, repo)
		ss.InitialLoad(ctx)
		if _, err := ss.Subscribe(nc); err != nil {
			slog.Error("failed to subscribe to symbol events", "error", err)
			os.Exit(1)
		}
		syms, err := repo.GetTrading(ctx, ignoredBaseAssets)
		if err != nil {
			slog.Error("failed to get trading symbols", "error", err)
			os.Exit(1)
		}
		symbolNames = make([]string, len(syms))
		for i, s := range syms {
			symbolNames[i] = strings.ToLower(s.Symbol)
		}
		api := kucoinSpot.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.BaseURL}, httpClient)
		runner = density.NewRunner(ctx, detector, nil, densityRepo, nc, "kucoin", "spot", ss.OnChange())
		for _, s := range syms {
			runner.SetBaseAsset(s.Symbol, s.BaseAsset)
		}
		obm = orderbook.NewKucoinSpotManager(api, ss.OnChange(), runner.OnBookDelta, cfg.BookBufferLimit, snapshotRetry)
		tradesMgr = trades.NewKucoinSpotStreamManager(tradesWsURL, cfg.SymbolsPerConnection, makeTradeHandler(runner))
		if cfg.ErosionEatenFraction > 0 {
			tradeChanges = ss.OnChange()
		}

	case "kucoin:futures":
		repo := database.NewKucoinFuturesSymbolRepo(pool)
		ss := symbolsync.NewKucoinFuturesSync(cfg.SymbolsAPIURL, repo)
		ss.InitialLoad(ctx)
		if _, err := ss.Subscribe(nc); err != nil {
			slog.Error("failed to subscribe to symbol events", "error", err)
			os.Exit(1)
		}
		syms, err := repo.GetTrading(ctx, ignoredBaseAssets)
		if err != nil {
			slog.Error("failed to get trading symbols", "error", err)
			os.Exit(1)
		}
		symbolNames = make([]string, len(syms))
		multipliers := make(map[string]float64, len(syms))
		for i, s := range syms {
			symbolNames[i] = strings.ToLower(s.Symbol)
			m, err := strconv.ParseFloat(s.Multiplier, 64)
			if err == nil && m > 0 {
				multipliers[s.Symbol] = m
			}
		}
		slog.Info("loaded kucoin futures multipliers", "count", len(multipliers))
		api := kucoinFutures.NewAPI(exchConfig.MarketConfig{BaseURL: cfg.BaseURL}, httpClient)
		runner = density.NewRunner(ctx, detector, nil, densityRepo, nc, "kucoin", "futures", ss.OnChange())
		for _, s := range syms {
			baseAsset := s.BaseAsset
			if baseAsset == "XBT" {
				baseAsset = "BTC"
			}
			runner.SetBaseAsset(s.Symbol, baseAsset)
		}
		obm = orderbook.NewKucoinFuturesManager(api, multipliers, ss.OnOrderbookChange(), runner.OnBookDelta, cfg.BookBufferLimit, snapshotRetry)
		tradesMgr = trades.NewKucoinFuturesStreamManager(tradesWsURL, cfg.SymbolsPerConnection, snapshotMultipliers(multipliers), makeTradeHandler(runner))
		if cfg.ErosionEatenFraction > 0 {
			tradeChanges = ss.OnChange()
		}

	case "okx:spot":
		repo := database.NewOkxSpotSymbolRepo(pool)
		ss := symbolsync.NewOkxSpotSync(cfg.SymbolsAPIURL, true, repo)
		ss.InitialLoad(ctx)
		if _, err := ss.Subscribe(nc); err != nil {
			slog.Error("failed to subscribe to symbol events", "error", err)
			os.Exit(1)
		}
		syms, err := repo.GetTrading(ctx, ignoredBaseAssets)
		if err != nil {
			slog.Error("failed to get trading symbols", "error", err)
			os.Exit(1)
		}
		symbolNames = make([]string, len(syms))
		for i, s := range syms {
			symbolNames[i] = strings.ToUpper(s.Symbol)
		}
		runner = density.NewRunner(ctx, detector, nil, densityRepo, nc, "okx", "spot", ss.OnChange())
		for _, s := range syms {
			runner.SetBaseAsset(s.Symbol, s.BaseAsset)
		}
		obm = orderbook.NewOkxSpotManager(cfg.WsURL, ss.OnChange(), runner.OnBookDelta)
		tradesMgr = trades.NewOkxSpotStreamManager(tradesWsURL, cfg.SymbolsPerConnection, makeTradeHandler(runner))
		if cfg.ErosionEatenFraction > 0 {
			tradeChanges = ss.OnChange()
		}

	case "okx:swap":
		repo := database.NewOkxSwapSymbolRepo(pool)
		ss := symbolsync.NewOkxSwapSync(cfg.SymbolsAPIURL, repo)
		ss.InitialLoad(ctx)
		if _, err := ss.Subscribe(nc); err != nil {
			slog.Error("failed to subscribe to symbol events", "error", err)
			os.Exit(1)
		}
		syms, err := repo.GetTrading(ctx, ignoredBaseAssets)
		if err != nil {
			slog.Error("failed to get trading symbols", "error", err)
			os.Exit(1)
		}
		symbolNames = make([]string, len(syms))
		multipliers := make(map[string]float64, len(syms))
		for i, s := range syms {
			symbolNames[i] = strings.ToUpper(s.Symbol)
			m, err := strconv.ParseFloat(s.Multiplier, 64)
			if err == nil && m > 0 {
				multipliers[s.Symbol] = m
			}
		}
		slog.Info("loaded okx swap multipliers", "count", len(multipliers))
		runner = density.NewRunner(ctx, detector, nil, densityRepo, nc, "okx", "swap", ss.OnChange())
		for _, s := range syms {
			runner.SetBaseAsset(s.Symbol, s.BaseAsset)
		}
		obm = orderbook.NewOkxSwapManager(cfg.WsURL, multipliers, ss.OnOrderbookChange(), runner.OnBookDelta)
		tradesMgr = trades.NewOkxSwapStreamManager(tradesWsURL, cfg.SymbolsPerConnection, snapshotMultipliers(multipliers), makeTradeHandler(runner))
		if cfg.ErosionEatenFraction > 0 {
			tradeChanges = ss.OnChange()
		}

	default:
		slog.Error("unsupported exchange/market", "key", key)
		os.Exit(1)
	}

	runner.SetOrderbookManager(obm)
	runner.SetApproachThresholds(cfg.ApproachEnterPercent, cfg.ApproachRearmPercent)
	runner.SetBaselineParams(cfg.DensityAvgRangePercent, cfg.DensityDustFraction, cfg.DensityBaselineIntervalSec)
	runner.SetClusterInterval(cfg.DensityClusterIntervalSec)
	runner.SetDistanceUpdateStep(cfg.DensityDistanceUpdateStep)
	runner.StartDBWriter(time.Duration(cfg.DensityFlushSeconds * float64(time.Second)))

	if purged, err := densityRepo.DeleteIgnoredBaseAssets(ctx, cfg.Exchange, cfg.MarketType, ignoredBaseAssets); err != nil {
		slog.Error("failed to purge ignored densities from db", "error", err)
	} else if purged > 0 {
		slog.Info("purged ignored densities from db", "count", purged)
	}

	restoreFromDB(ctx, densityRepo, detector, cfg.Exchange, cfg.MarketType, ignoredSet)
	restoreClustersFromDB(ctx, densityRepo, detector, cfg.Exchange, cfg.MarketType)

	slog.Info("tracking symbols", "count", len(symbolNames))

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	promMux := http.NewServeMux()
	promMux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	if cfg.PprofAddr != "" {
		runtime.SetMutexProfileFraction(5)
		runtime.SetBlockProfileRate(100000)
		pprofMux := http.NewServeMux()
		pprofMux.HandleFunc("GET /debug/pprof/", pprof.Index)
		pprofMux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
		pprofMux.HandleFunc("GET /debug/pprof/heap", pprof.Index)
		pprofMux.HandleFunc("GET /debug/pprof/mutex", pprof.Index)
		pprofMux.HandleFunc("GET /debug/pprof/block", pprof.Index)
		go func() {
			if err := http.ListenAndServe(cfg.PprofAddr, pprofMux); err != nil && err != http.ErrServerClosed {
				slog.Error("pprof server error", "error", err)
			}
		}()
	}
	promServer := &http.Server{
		Addr:         ":8080",
		Handler:      promMux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 5 * time.Second,
	}
	go func() {
		if err := promServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server error", "error", err)
		}
	}()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); obm.Run(ctx, symbolNames) }()
	go func() { defer wg.Done(); runner.HandleChanges(ctx) }()

	if cfg.ErosionEatenFraction > 0 {
		wg.Add(2)
		go func() { defer wg.Done(); tradesMgr.Run(ctx, symbolNames) }()
		go func() {
			defer wg.Done()
			subscribed := make(map[string]struct{}, len(symbolNames))
			for _, s := range symbolNames {
				subscribed[s] = struct{}{}
			}
			for {
				select {
				case <-ctx.Done():
					return
				case change := <-tradeChanges:
					sym := strings.ToLower(change.Symbol)
					if change.Active {
						if _, ok := subscribed[sym]; ok {
							continue
						}
						subscribed[sym] = struct{}{}
						tradesMgr.AddSymbol(ctx, sym)
					} else {
						if _, ok := subscribed[sym]; !ok {
							continue
						}
						delete(subscribed, sym)
						tradesMgr.RemoveSymbol(sym)
					}
				}
			}
		}()
		slog.Info("density erosion trade stream enabled", "exchange", cfg.Exchange, "market", cfg.MarketType)
	}

	slog.Info("densities started", "exchange", cfg.Exchange, "market", cfg.MarketType, "symbols", len(symbolNames))

	<-ctx.Done()
	slog.Info("densities shutting down")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	promServer.Shutdown(shutdownCtx)
	wg.Wait()
}

func restoreFromDB(ctx context.Context, repo *database.DensityRepo, det *density.Detector, exchange, marketType string, ignored map[string]struct{}) {
	rows, err := repo.GetByExchangeMarket(ctx, exchange, marketType)
	if err != nil {
		slog.Error("failed to restore densities from db", "error", err)
		return
	}
	if len(rows) == 0 {
		return
	}
	entries := make([]density.TrackedDensity, 0, len(rows))
	for _, r := range rows {
		if _, skip := ignored[r.BaseAsset]; skip {
			continue
		}
		td := density.TrackedDensity{
			Symbol:     r.Symbol,
			Price:      r.Price,
			VolumeUSDT: r.VolumeUSDT,
			Side:       density.Side(r.Side),
			State:      density.Confirmed,
			BaseSize:   det.LegacyBaseSize(r.BaseAsset),
			AvgLevel:   r.AvgLevelUSDT,
			SizeClass:  density.SizeClass(r.SizeClass),
			InV2:       r.SizeClass != "",
			LastSeen:   float64(r.LastSeenAt.Unix()),
		}
		td.CrossedAt[0] = float64(r.Crossed1xAt.Unix())
		if r.Crossed2xAt != nil {
			td.CrossedAt[1] = float64(r.Crossed2xAt.Unix())
		}
		if r.Crossed3xAt != nil {
			td.CrossedAt[2] = float64(r.Crossed3xAt.Unix())
		}
		if r.Crossed4xAt != nil {
			td.CrossedAt[3] = float64(r.Crossed4xAt.Unix())
		}
		if r.Crossed5xAt != nil {
			td.CrossedAt[4] = float64(r.Crossed5xAt.Unix())
		}
		if r.Crossed6xAt != nil {
			td.CrossedAt[5] = float64(r.Crossed6xAt.Unix())
		}
		if r.Crossed7xAt != nil {
			td.CrossedAt[6] = float64(r.Crossed7xAt.Unix())
		}
		if r.Crossed8xAt != nil {
			td.CrossedAt[7] = float64(r.Crossed8xAt.Unix())
		}
		if r.Crossed9xAt != nil {
			td.CrossedAt[8] = float64(r.Crossed9xAt.Unix())
		}
		if r.Crossed10xAt != nil {
			td.CrossedAt[9] = float64(r.Crossed10xAt.Unix())
		}
		entries = append(entries, td)
	}
	det.Restore(entries)
	slog.Info("restored densities from db", "count", len(entries))
}

func restoreClustersFromDB(ctx context.Context, repo *database.DensityRepo, det *density.Detector, exchange, marketType string) {
	rows, err := repo.GetClustersByExchangeMarket(ctx, exchange, marketType)
	if err != nil {
		slog.Error("failed to restore density clusters from db", "error", err)
		return
	}
	entries := make([]density.TrackedCluster, 0, len(rows))
	for _, r := range rows {
		levels := make([]density.ClusterLevel, len(r.Levels))
		for i, l := range r.Levels {
			levels[i] = density.ClusterLevel{Price: l.Price, VolumeUSDT: l.VolumeUSDT}
		}
		first := float64(r.FirstSeenAt.UnixNano()) / 1e9
		entries = append(entries, density.TrackedCluster{
			ID:         r.ClusterID,
			Symbol:     r.Symbol,
			Side:       density.Side(r.Side),
			PriceFrom:  r.PriceFrom,
			PriceTo:    r.PriceTo,
			VolumeUSDT: r.VolumeUSDT,
			AvgLevel:   r.AvgLevelUSDT,
			SizeClass:  density.SizeClass(r.SizeClass),
			Levels:     levels,
			State:      density.Confirmed,
			FirstSeen:  first,
			ConfirmAt:  first,
			LastSeen:   float64(r.LastSeenAt.Unix()),
		})
	}
	det.RestoreClusters(entries)
	if len(entries) > 0 {
		slog.Info("restored density clusters from db", "count", len(entries))
	}
}

func makeTradeHandler(runner *density.Runner) func(symbol string, price, qty float64, isBuy bool, ts time.Time) {
	return func(symbol string, price, qty float64, isBuy bool, ts time.Time) {
		runner.OnTrade(symbol, isBuy, price, price*qty, ts.UnixMilli())
	}
}

func snapshotMultipliers(m map[string]float64) func(string) float64 {
	cp := make(map[string]float64, len(m))
	for k, v := range m {
		cp[k] = v
	}
	return func(symbol string) float64 { return cp[symbol] }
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

func toSet(items []string) map[string]struct{} {
	set := make(map[string]struct{}, len(items))
	for _, item := range items {
		set[item] = struct{}{}
	}
	return set
}
