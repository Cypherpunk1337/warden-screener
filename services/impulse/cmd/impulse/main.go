package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"warden/services/impulse/internal/config"
	"warden/services/impulse/internal/database"
	"warden/services/impulse/internal/detector"
	"warden/services/impulse/internal/stream"
	"warden/services/impulse/internal/symbols"
)

type aggtradeImpulseEvent struct {
	Symbol          string  `json:"symbol"`
	BaseAsset       string  `json:"base_asset"`
	Exchange        string  `json:"exchange"`
	MarketType      string  `json:"market_type"`
	Direction       string  `json:"direction"`
	BasePrice       float64 `json:"base_price"`
	Price           float64 `json:"price"`
	Distance        float64 `json:"distance"`
	Timestamp       int64   `json:"timestamp"`
	TotalBuyVolume  float64 `json:"total_buy_volume"`
	TotalSellVolume float64 `json:"total_sell_volume"`
	NetVolume       float64 `json:"net_volume"`
	TradesCount     int     `json:"trades_count"`
}

type bigTradeEvent struct {
	Symbol     string  `json:"symbol"`
	BaseAsset  string  `json:"base_asset"`
	Exchange   string  `json:"exchange"`
	MarketType string  `json:"market_type"`
	Side       string  `json:"side"`
	Notional   float64 `json:"notional"`
	Qty        float64 `json:"qty"`
	FirstPrice float64 `json:"first_price"`
	LastPrice  float64 `json:"last_price"`
	MovePct    float64 `json:"move_pct"`
	Levels     int     `json:"levels"`
	Trades     int     `json:"trades"`
	Timestamp  int64   `json:"timestamp"`
}

type klineImpulseEvent struct {
	Symbol     string  `json:"symbol"`
	BaseAsset  string  `json:"base_asset"`
	Exchange   string  `json:"exchange"`
	MarketType string  `json:"market_type"`
	Direction  string  `json:"direction"`
	Percent    float64 `json:"percent"`
	Interval   string  `json:"interval"`
	Timestamp  int64   `json:"timestamp"`
}

type candleEvent struct {
	Symbol     string  `json:"symbol"`
	Interval   string  `json:"interval"`
	OpenTime   int64   `json:"open_time"`
	CloseTime  int64   `json:"close_time"`
	Open       float64 `json:"open"`
	High       float64 `json:"high"`
	Low        float64 `json:"low"`
	Close      float64 `json:"close"`
	VolumeUSDT float64 `json:"volume_usdt"`
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	cfg, err := config.FromEnv()
	if err != nil {
		slog.Error("config load failed", "error", err)
		os.Exit(1)
	}
	if cfg.BigTradeFlushMs <= 0 {
		slog.Error("BIG_TRADE_FLUSH_MS must be positive")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database connect failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	nc, err := nats.Connect(cfg.NatsURL)
	if err != nil {
		slog.Error("nats connect failed", "error", err)
		os.Exit(1)
	}
	defer nc.Close()

	impulsesRepo := database.NewImpulsesRepo(pool)
	klineImpulsesRepo := database.NewKlineImpulsesRepo(pool)
	bigTradesRepo := database.NewBigTradesRepo(pool)

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	var ready atomic.Bool
	if cfg.PprofAddr != "" {
		pprofMux := http.NewServeMux()
		pprofMux.HandleFunc("GET /debug/pprof/", pprof.Index)
		pprofMux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
		go func() {
			if err := http.ListenAndServe(cfg.PprofAddr, pprofMux); err != nil && err != http.ErrServerClosed {
				slog.Error("pprof server error", "error", err)
			}
		}()
	}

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
		WriteTimeout: 5 * time.Second,
	}
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server error", "error", err)
		}
	}()

	key := cfg.Exchange + ":" + cfg.MarketType
	switch key {
	case "binance:futures":
		runBinanceFutures(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	case "binance:spot":
		runBinanceSpot(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	case "bybit:linear":
		runBybitLinear(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	case "gate:spot":
		runGateSpot(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	case "bybit:spot":
		runBybitSpot(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	case "okx:swap":
		runOkxSwap(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	case "gate:futures":
		runGateFutures(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	case "okx:spot":
		runOkxSpot(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	case "aster:futures":
		runAsterFutures(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	case "aster:spot":
		runAsterSpot(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	case "bitget:futures":
		runBitgetFutures(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	case "bitget:spot":
		runBitgetSpot(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	case "hyperliquid:futures":
		runHyperliquidFutures(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	case "kucoin:futures":
		runKucoinFutures(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	case "kucoin:spot":
		runKucoinSpot(ctx, cfg, nc, impulsesRepo, klineImpulsesRepo, bigTradesRepo, &ready)
	default:
		slog.Error("unsupported exchange/market", "key", key)
		os.Exit(1)
	}
}

func runOkxSwap(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewOkxSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.okx.swap"
	bigTradeSubject := "bigtrade.detected.okx.swap"
	klineSubject := "impulse.kline.okx.swap"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.okx.swap"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	multiplierProvider := func(symbol string) float64 {
		sym, ok := store.Get(symbol)
		if !ok {
			return 0
		}
		return sym.Multiplier
	}
	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	sm := stream.NewOkxStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, multiplierProvider, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runBinanceFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBinanceSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.binance.futures"
	bigTradeSubject := "bigtrade.detected.binance.futures"
	klineSubject := "impulse.kline.binance.futures"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.binance.futures"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	sm := stream.NewBinanceStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runBybitLinear(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBybitSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.bybit.linear"
	bigTradeSubject := "bigtrade.detected.bybit.linear"
	klineSubject := "impulse.kline.bybit.linear"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.bybit.linear"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	sm := stream.NewBybitStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

type symbolManager interface {
	AddSymbol(ctx context.Context, symbol string)
	RemoveSymbol(symbol string)
}

func handleChanges(ctx context.Context, changes <-chan symbols.SymbolChange, sm symbolManager, det *detector.AggTradeDetector) {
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
				det.RemoveSymbol(change.Symbol)
				slog.Info("symbol removed", "symbol", change.Symbol)
			}
		}
	}
}

func startStaleCleanup(ctx context.Context, det *detector.AggTradeDetector) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			det.PruneStale(time.Now(), 60*time.Second)
		}
	}
}

func publishAggtrade(nc *nats.Conn, subject string, event aggtradeImpulseEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("marshal aggtrade impulse event failed", "error", err)
		return
	}
	if err := nc.Publish(subject, data); err != nil {
		slog.Error("publish aggtrade impulse event failed", "subject", subject, "error", err)
	}
}

func publishBigTrade(nc *nats.Conn, subject string, event bigTradeEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("marshal big trade event failed", "error", err)
		return
	}
	if err := nc.Publish(subject, data); err != nil {
		slog.Error("publish big trade event failed", "subject", subject, "error", err)
	}
}

func newBigTradeDetector(
	ctx context.Context,
	nc *nats.Conn,
	subject string,
	exchange string,
	marketType string,
	window time.Duration,
	ignoredSymbols []string,
	minNotionalUsd float64,
	repo *database.BigTradesRepo,
	baseAsset func(symbol string) string,
) *detector.BigTradeDetector {
	return detector.NewBigTradeDetector(window, ignoredSymbols, func(bt detector.BigTrade) {
		if bt.Notional < minNotionalUsd {
			return
		}
		if repo != nil {
			go func() {
				if err := repo.Insert(ctx, database.BigTrade{
					BaseAsset:  baseAsset(bt.Symbol),
					Symbol:     bt.Symbol,
					Exchange:   exchange,
					MarketType: marketType,
					Side:       bt.Side,
					Notional:   bt.Notional,
					Qty:        bt.Qty,
					FirstPrice: bt.FirstPrice,
					LastPrice:  bt.LastPrice,
					MovePct:    bt.MovePct,
					Levels:     bt.Levels,
					Trades:     bt.Trades,
					Timestamp:  bt.Timestamp,
				}); err != nil {
					slog.Error("insert big trade failed", "symbol", bt.Symbol, "error", err)
				}
			}()
		}
		publishBigTrade(nc, subject, bigTradeEvent{
			Symbol:     bt.Symbol,
			BaseAsset:  baseAsset(bt.Symbol),
			Exchange:   exchange,
			MarketType: marketType,
			Side:       bt.Side,
			Notional:   bt.Notional,
			Qty:        bt.Qty,
			FirstPrice: bt.FirstPrice,
			LastPrice:  bt.LastPrice,
			MovePct:    bt.MovePct,
			Levels:     bt.Levels,
			Trades:     bt.Trades,
			Timestamp:  bt.Timestamp.UnixMilli(),
		})
	})
}

func startKlineImpulseRetention(ctx context.Context, repo *database.KlineImpulsesRepo, exchange, marketType string, days int) {
	if repo == nil || days <= 0 {
		return
	}
	ticker := time.NewTicker(impulseRetentionInterval)
	defer ticker.Stop()
	for {
		cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
		deleted, err := repo.DeleteOlderThan(ctx, exchange, marketType, cutoff, impulseRetentionBatch)
		if err != nil {
			slog.Error("kline impulse retention failed", "exchange", exchange, "error", err)
		} else if deleted > 0 {
			slog.Info("kline impulses pruned", "exchange", exchange, "deleted", deleted, "older_than", cutoff)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

const (
	impulseRetentionInterval = time.Hour
	impulseRetentionBatch    = 10000
)

func startImpulseRetention(ctx context.Context, repo *database.ImpulsesRepo, exchange, marketType string, days int) {
	if repo == nil || days <= 0 {
		return
	}
	ticker := time.NewTicker(impulseRetentionInterval)
	defer ticker.Stop()
	for {
		cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
		deleted, err := repo.DeleteOlderThan(ctx, exchange, marketType, cutoff, impulseRetentionBatch)
		if err != nil {
			slog.Error("impulse retention failed", "exchange", exchange, "error", err)
		} else if deleted > 0 {
			slog.Info("impulses pruned", "exchange", exchange, "market_type", marketType, "deleted", deleted, "older_than", cutoff)
			if deleted >= impulseRetentionBatch {
				compacted, err := repo.CompactStorage(ctx)
				if err != nil {
					slog.Error("impulse storage compaction failed", "exchange", exchange, "error", err)
				} else if compacted {
					slog.Info("impulses storage compacted", "exchange", exchange)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

const bigTradeRetentionInterval = time.Hour

func startBigTradeRetention(ctx context.Context, repo *database.BigTradesRepo, exchange, marketType string, days int) {
	if repo == nil || days <= 0 {
		return
	}
	ticker := time.NewTicker(bigTradeRetentionInterval)
	defer ticker.Stop()
	for {
		cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
		deleted, err := repo.DeleteOlderThan(ctx, exchange, marketType, cutoff)
		if err != nil {
			slog.Error("big trade retention failed", "exchange", exchange, "error", err)
		} else if deleted > 0 {
			slog.Info("big trades pruned", "exchange", exchange, "market_type", marketType, "deleted", deleted, "older_than", cutoff)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func startBigTradeFlush(ctx context.Context, d *detector.BigTradeDetector, window time.Duration) {
	ticker := time.NewTicker(window)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			d.Flush(now)
		}
	}
}

func publishKline(nc *nats.Conn, subject string, event klineImpulseEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("marshal kline impulse event failed", "error", err)
		return
	}
	if err := nc.Publish(subject, data); err != nil {
		slog.Error("publish kline impulse event failed", "subject", subject, "error", err)
	}
}

func runBinanceSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBinanceSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.binance.spot"
	bigTradeSubject := "bigtrade.detected.binance.spot"
	klineSubject := "impulse.kline.binance.spot"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.binance.spot"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	sm := stream.NewBinanceSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runBybitSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBybitSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.bybit.spot"
	bigTradeSubject := "bigtrade.detected.bybit.spot"
	klineSubject := "impulse.kline.bybit.spot"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.bybit.spot"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	sm := stream.NewBybitSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runOkxSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewOkxSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.okx.spot"
	bigTradeSubject := "bigtrade.detected.okx.spot"
	klineSubject := "impulse.kline.okx.spot"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.okx.spot"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	sm := stream.NewOkxSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runGateSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewGateSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.gate.spot"
	bigTradeSubject := "bigtrade.detected.gate.spot"
	klineSubject := "impulse.kline.gate.spot"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.gate.spot"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	sm := stream.NewGateSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runGateFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewGateSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.gate.futures"
	bigTradeSubject := "bigtrade.detected.gate.futures"
	klineSubject := "impulse.kline.gate.futures"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.gate.futures"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	multiplierProvider := func(symbol string) float64 {
		sym, ok := store.Get(symbol)
		if !ok {
			return 0
		}
		return sym.Multiplier
	}
	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	sm := stream.NewGateFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, multiplierProvider, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runAsterFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewAsterSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.aster.futures"
	bigTradeSubject := "bigtrade.detected.aster.futures"
	klineSubject := "impulse.kline.aster.futures"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.aster.futures"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	sm := stream.NewAsterFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runAsterSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewAsterSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.aster.spot"
	bigTradeSubject := "bigtrade.detected.aster.spot"
	klineSubject := "impulse.kline.aster.spot"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.aster.spot"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	sm := stream.NewAsterSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runBitgetFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBitgetSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.bitget.futures"
	bigTradeSubject := "bigtrade.detected.bitget.futures"
	klineSubject := "impulse.kline.bitget.futures"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.bitget.futures"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	sm := stream.NewBitgetFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runBitgetSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewBitgetSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.bitget.spot"
	bigTradeSubject := "bigtrade.detected.bitget.spot"
	klineSubject := "impulse.kline.bitget.spot"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.bitget.spot"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	sm := stream.NewBitgetSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runHyperliquidFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewHyperliquidSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.hyperliquid.futures"
	bigTradeSubject := "bigtrade.detected.hyperliquid.futures"
	klineSubject := "impulse.kline.hyperliquid.futures"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.hyperliquid.futures"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	sm := stream.NewHyperliquidFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runKucoinFutures(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewKucoinSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.kucoin.futures"
	bigTradeSubject := "bigtrade.detected.kucoin.futures"
	klineSubject := "impulse.kline.kucoin.futures"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.kucoin.futures"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	multiplierProvider := func(symbol string) float64 {
		sym, ok := store.Get(symbol)
		if !ok {
			return 1
		}
		return sym.Multiplier
	}
	sm := stream.NewKucoinFuturesStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, multiplierProvider, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}

func runKucoinSpot(ctx context.Context, cfg config.Config, nc *nats.Conn, repo *database.ImpulsesRepo, klineRepo *database.KlineImpulsesRepo, bigTradesRepo *database.BigTradesRepo, ready *atomic.Bool) {
	store := symbols.NewStore()
	ss := symbols.NewKucoinSync(cfg.SymbolsAPIURL, cfg.MarketType, store)

	if err := ss.InitialLoad(ctx); err != nil {
		slog.Error("initial symbol load failed", "error", err)
		os.Exit(1)
	}
	if _, err := ss.Subscribe(nc); err != nil {
		slog.Error("symbol subscribe failed", "error", err)
		os.Exit(1)
	}

	changes := ss.OnChange()

	symbolNames := store.GetTrading()
	slog.Info("loaded symbols", "count", len(symbolNames))

	aggtradeSubject := "impulse.aggtrade.kucoin.spot"
	bigTradeSubject := "bigtrade.detected.kucoin.spot"
	klineSubject := "impulse.kline.kucoin.spot"

	aggDetector := detector.NewAggTradeDetector(cfg.Threshold1s, func(imp detector.AggTradeImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		go func() {
			if err := repo.Insert(context.Background(), database.Impulse{
				BaseAsset:       sym.BaseAsset,
				Symbol:          imp.Symbol,
				Exchange:        cfg.Exchange,
				MarketType:      cfg.MarketType,
				Direction:       imp.Direction,
				BasePrice:       imp.BasePrice,
				Price:           imp.Price,
				Distance:        imp.Distance,
				Timestamp:       imp.Timestamp,
				TotalBuyVolume:  imp.TotalBuyVolume,
				TotalSellVolume: imp.TotalSellVolume,
				NetVolume:       imp.NetVolume,
				TradesCount:     imp.TradesCount,
			}); err != nil {
				slog.Error("insert impulse failed", "symbol", imp.Symbol, "error", err)
			}
		}()

		publishAggtrade(nc, aggtradeSubject, aggtradeImpulseEvent{
			Symbol:          imp.Symbol,
			BaseAsset:       sym.BaseAsset,
			Exchange:        cfg.Exchange,
			MarketType:      cfg.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		})

		slog.Info("impulse detected",
			"type", "aggtrade",
			"symbol", imp.Symbol,
			"direction", imp.Direction,
			"distance", imp.Distance,
			"net_volume", imp.NetVolume,
		)
	})

	klineDetector := detector.NewKlineDetector(cfg.Threshold1m, cfg.Threshold5m, func(imp detector.KlineImpulse) {
		sym, ok := store.Get(imp.Symbol)
		if !ok {
			return
		}

		if klineRepo != nil {
			go func() {
				if err := klineRepo.Insert(context.Background(), database.KlineImpulse{
					BaseAsset:  sym.BaseAsset,
					Symbol:     imp.Symbol,
					Exchange:   cfg.Exchange,
					MarketType: cfg.MarketType,
					Interval:   imp.Interval,
					Direction:  imp.Direction,
					Percent:    imp.Percent,
					Timestamp:  time.UnixMilli(imp.Timestamp),
				}); err != nil {
					slog.Error("insert kline impulse failed", "symbol", imp.Symbol, "error", err)
				}
			}()
		}

		publishKline(nc, klineSubject, klineImpulseEvent{
			Symbol:     imp.Symbol,
			BaseAsset:  sym.BaseAsset,
			Exchange:   cfg.Exchange,
			MarketType: cfg.MarketType,
			Direction:  imp.Direction,
			Percent:    imp.Percent,
			Interval:   imp.Interval,
			Timestamp:  imp.Timestamp,
		})

		slog.Info("impulse detected",
			"type", "kline",
			"symbol", imp.Symbol,
			"interval", imp.Interval,
			"direction", imp.Direction,
			"percent", imp.Percent,
		)
	})

	candleSubject := "candle.closed.kucoin.spot"
	if _, err := nc.Subscribe(candleSubject, func(msg *nats.Msg) {
		var ev candleEvent
		if err := json.Unmarshal(msg.Data, &ev); err != nil {
			slog.Error("unmarshal candle event failed", "error", err)
			return
		}
		klineDetector.ProcessCandle(ev.Symbol, ev.Interval, ev.Open, ev.High, ev.Low, ev.Close, ev.CloseTime)
	}); err != nil {
		slog.Error("subscribe candle.closed failed", "error", err)
		os.Exit(1)
	}

	go startStaleCleanup(ctx, aggDetector)

	baseAssetOf := func(symbol string) string {
		sym, ok := store.Get(symbol)
		if !ok {
			return ""
		}
		return sym.BaseAsset
	}
	bigWindow := time.Duration(cfg.BigTradeWindowMs) * time.Millisecond
	bigTradeIgnored := strings.Split(cfg.BigTradeIgnoredAssets, ",")
	bigDetector := newBigTradeDetector(ctx, nc, bigTradeSubject, cfg.Exchange, cfg.MarketType, bigWindow, bigTradeIgnored, cfg.BigTradeMinNotionalUsd, bigTradesRepo, baseAssetOf)
	go startBigTradeFlush(ctx, bigDetector, time.Duration(cfg.BigTradeFlushMs)*time.Millisecond)
	go startBigTradeRetention(ctx, bigTradesRepo, cfg.Exchange, cfg.MarketType, cfg.BigTradeRetentionDays)
	go startImpulseRetention(ctx, repo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	go startKlineImpulseRetention(ctx, klineRepo, cfg.Exchange, cfg.MarketType, cfg.ImpulseRetentionDays)
	onTrade := func(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
		aggDetector.ProcessTrade(symbol, price, qty, isBuy, ts)
		if bigDetector.IsIgnored(baseAssetOf(symbol)) {
			return
		}
		bigDetector.Add(symbol, price, qty, isBuy, ts, firstTradeID, lastTradeID)
	}
	sm := stream.NewKucoinSpotStreamManager(cfg.WsURL, cfg.SymbolsPerConnection, store.GetTrading, onTrade)

	go handleChanges(ctx, changes, sm, aggDetector)

	ready.Store(true)
	slog.Info("impulse started", "exchange", cfg.Exchange, "market_type", cfg.MarketType, "symbols", len(symbolNames))
	sm.Run(ctx, symbolNames)
}
