package worker

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	"warden/services/alerts/internal/chartsend"
	"warden/services/alerts/internal/database"
	"warden/services/alerts/internal/detector"
	"warden/services/alerts/internal/notifier"
	"warden/services/alerts/internal/prefs"
	"warden/services/alerts/internal/registry"
	"warden/services/alerts/internal/stream"
	"warden/services/alerts/internal/telegram"
)

const (
	ExchangeBinance = "binance"
	MarketFutures   = "futures"
	ExchangeBybit   = "bybit"
	MarketLinear    = "linear"
	ExchangeOkx     = "okx"
	MarketSwap      = "swap"
	MarketSpot      = "spot"
	ExchangeGate    = "gate"
)

const (
	SubjectAlertCreated = "alerts.internal.created"
	SubjectAlertUpdated = "alerts.internal.updated"
	SubjectAlertDeleted = "alerts.internal.deleted"

	SubjectTrendCreated = "alerts.internal.trend.created"
	SubjectTrendUpdated = "alerts.internal.trend.updated"
	SubjectTrendDeleted = "alerts.internal.trend.deleted"
)

type AlertCreatedEvent struct {
	AlertID  uuid.UUID `json:"alert_id"`
	UserID   uuid.UUID `json:"user_id"`
	Exchange string    `json:"exchange"`
	Market   string    `json:"market"`
	Symbol   string    `json:"symbol"`
	Price    float64   `json:"price"`
}

type AlertUpdatedEvent struct {
	AlertID  uuid.UUID `json:"alert_id"`
	UserID   uuid.UUID `json:"user_id"`
	Exchange string    `json:"exchange"`
	Market   string    `json:"market"`
	Symbol   string    `json:"symbol"`
	Price    float64   `json:"price"`
}

type AlertDeletedEvent struct {
	AlertID  uuid.UUID `json:"alert_id"`
	Exchange string    `json:"exchange"`
	Market   string    `json:"market"`
	Symbol   string    `json:"symbol"`
}

type TrendUpsertEvent struct {
	AlertID   uuid.UUID `json:"alert_id"`
	UserID    uuid.UUID `json:"user_id"`
	Exchange  string    `json:"exchange"`
	Market    string    `json:"market"`
	Symbol    string    `json:"symbol"`
	T1        int64     `json:"t1"`
	P1        float64   `json:"p1"`
	T2        int64     `json:"t2"`
	P2        float64   `json:"p2"`
	Direction string    `json:"direction"`
}

type TrendDeletedEvent struct {
	AlertID  uuid.UUID `json:"alert_id"`
	Exchange string    `json:"exchange"`
	Market   string    `json:"market"`
	Symbol   string    `json:"symbol"`
}

type Manager struct {
	repo      *database.AlertsRepo
	trendRepo *database.TrendAlertsRepo
	nc        *nats.Conn

	store      *registry.Store
	trendStore *registry.TrendStore

	detector      *detector.Crossing
	trendDetector *detector.Trendline

	notifier *notifier.Dispatcher

	binanceFutures     *stream.BinanceFuturesTicker
	bybitLinear        *stream.BybitLinearTicker
	okxSwap            *stream.OkxSwapTicker
	binanceSpot        *stream.BinanceSpotTicker
	bybitSpot          *stream.BybitSpotTicker
	okxSpot            *stream.OkxSpotTicker
	gateFutures        *stream.GateFuturesTicker
	gateSpot           *stream.GateSpotTicker
	asterFutures       *stream.AsterFuturesTicker
	asterSpot          *stream.AsterSpotTicker
	bitgetFutures      *stream.BitgetFuturesTicker
	bitgetSpot         *stream.BitgetSpotTicker
	kucoinFutures      *stream.KucoinFuturesTicker
	kucoinSpot         *stream.KucoinSpotTicker
	hyperliquidFutures *stream.HyperliquidFuturesTicker
}

func NewManager(
	repo *database.AlertsRepo,
	trendRepo *database.TrendAlertsRepo,
	prefs *prefs.Cache,
	nc *nats.Conn,
	bot *telegram.Bot,
	recipient *telegram.Recipient,
	binanceFuturesWsURL string,
	bybitLinearWsURL string,
	okxSwapWsURL string,
	binanceSpotWsURL string,
	bybitSpotWsURL string,
	okxSpotWsURL string,
	gateFuturesWsURL string,
	gateSpotWsURL string,
	asterFuturesWsURL string,
	asterSpotWsURL string,
	symbolsPerConnection int,
	bitgetWsURL string,
	bitgetSymbolsPerConnection int,
	kucoinSpotWsURL string,
	kucoinFuturesWsURL string,
	kucoinSymbolsPerConnection int,
	hyperliquidFuturesWsURL string,
	hyperliquidSymbolsPerConnection int,
	charts *chartsend.Sender,
) *Manager {
	store := registry.NewStore()
	trendStore := registry.NewTrendStore()
	det := detector.NewCrossing(store)
	trendDet := detector.NewTrendline(trendStore)
	disp := notifier.NewDispatcher(repo, trendRepo, prefs, nc, bot, recipient, charts)

	m := &Manager{
		repo:          repo,
		trendRepo:     trendRepo,
		nc:            nc,
		store:         store,
		trendStore:    trendStore,
		detector:      det,
		trendDetector: trendDet,
		notifier:      disp,
	}

	m.binanceFutures = stream.NewBinanceFuturesTicker(binanceFuturesWsURL, symbolsPerConnection, m.onTickHandler(ExchangeBinance, MarketFutures))
	m.bybitLinear = stream.NewBybitLinearTicker(bybitLinearWsURL, symbolsPerConnection, m.onTickHandler(ExchangeBybit, MarketLinear))
	m.okxSwap = stream.NewOkxSwapTicker(okxSwapWsURL, symbolsPerConnection, m.onTickHandler(ExchangeOkx, MarketSwap))
	m.binanceSpot = stream.NewBinanceSpotTicker(binanceSpotWsURL, symbolsPerConnection, m.onTickHandler("binance", "spot"))
	m.bybitSpot = stream.NewBybitSpotTicker(bybitSpotWsURL, symbolsPerConnection, m.onTickHandler("bybit", "spot"))
	m.okxSpot = stream.NewOkxSpotTicker(okxSpotWsURL, symbolsPerConnection, m.onTickHandler("okx", "spot"))
	m.gateFutures = stream.NewGateFuturesTicker(gateFuturesWsURL, symbolsPerConnection, m.onTickHandler("gate", "futures"))
	m.gateSpot = stream.NewGateSpotTicker(gateSpotWsURL, symbolsPerConnection, m.onTickHandler("gate", "spot"))
	m.asterFutures = stream.NewAsterFuturesTicker(asterFuturesWsURL, symbolsPerConnection, m.onTickHandler("aster", "futures"))
	m.asterSpot = stream.NewAsterSpotTicker(asterSpotWsURL, symbolsPerConnection, m.onTickHandler("aster", "spot"))
	m.bitgetFutures = stream.NewBitgetFuturesTicker(bitgetWsURL, bitgetSymbolsPerConnection, m.onTickHandler("bitget", "futures"))
	m.bitgetSpot = stream.NewBitgetSpotTicker(bitgetWsURL, bitgetSymbolsPerConnection, m.onTickHandler("bitget", "spot"))
	m.kucoinFutures = stream.NewKucoinFuturesTicker(kucoinFuturesWsURL, kucoinSymbolsPerConnection, m.onTickHandler("kucoin", "futures"))
	m.kucoinSpot = stream.NewKucoinSpotTicker(kucoinSpotWsURL, kucoinSymbolsPerConnection, m.onTickHandler("kucoin", "spot"))
	m.hyperliquidFutures = stream.NewHyperliquidFuturesTicker(hyperliquidFuturesWsURL, hyperliquidSymbolsPerConnection, m.onTickHandler("hyperliquid", "futures"))
	return m
}

func (m *Manager) Run(ctx context.Context) error {
	active, err := m.repo.ListActive(ctx)
	if err != nil {
		return err
	}
	m.store.Load(active)
	slog.Info("alerts loaded", "count", len(active))

	trendActive, err := m.trendRepo.ListActive(ctx)
	if err != nil {
		return err
	}
	m.trendStore.Load(trendActive)
	slog.Info("trend alerts loaded", "count", len(trendActive))

	binanceSymbols := unionSymbols(
		m.store.SymbolsByExchange(ExchangeBinance, MarketFutures),
		m.trendStore.SymbolsByExchange(ExchangeBinance, MarketFutures),
	)
	bybitSymbols := unionSymbols(
		m.store.SymbolsByExchange(ExchangeBybit, MarketLinear),
		m.trendStore.SymbolsByExchange(ExchangeBybit, MarketLinear),
	)
	okxSymbols := unionSymbols(
		m.store.SymbolsByExchange(ExchangeOkx, MarketSwap),
		m.trendStore.SymbolsByExchange(ExchangeOkx, MarketSwap),
	)

	go m.binanceFutures.Run(ctx, binanceSymbols)
	go m.bybitLinear.Run(ctx, bybitSymbols)
	go m.okxSwap.Run(ctx, okxSymbols)
	go m.binanceSpot.Run(ctx, unionSymbols(m.store.SymbolsByExchange("binance", "spot"), m.trendStore.SymbolsByExchange("binance", "spot")))
	go m.bybitSpot.Run(ctx, unionSymbols(m.store.SymbolsByExchange("bybit", "spot"), m.trendStore.SymbolsByExchange("bybit", "spot")))
	go m.okxSpot.Run(ctx, unionSymbols(m.store.SymbolsByExchange("okx", "spot"), m.trendStore.SymbolsByExchange("okx", "spot")))
	go m.gateFutures.Run(ctx, unionSymbols(m.store.SymbolsByExchange("gate", "futures"), m.trendStore.SymbolsByExchange("gate", "futures")))
	go m.gateSpot.Run(ctx, unionSymbols(m.store.SymbolsByExchange("gate", "spot"), m.trendStore.SymbolsByExchange("gate", "spot")))
	go m.asterFutures.Run(ctx, unionSymbols(m.store.SymbolsByExchange("aster", "futures"), m.trendStore.SymbolsByExchange("aster", "futures")))
	go m.asterSpot.Run(ctx, unionSymbols(m.store.SymbolsByExchange("aster", "spot"), m.trendStore.SymbolsByExchange("aster", "spot")))
	go m.bitgetFutures.Run(ctx, unionSymbols(m.store.SymbolsByExchange("bitget", "futures"), m.trendStore.SymbolsByExchange("bitget", "futures")))
	go m.bitgetSpot.Run(ctx, unionSymbols(m.store.SymbolsByExchange("bitget", "spot"), m.trendStore.SymbolsByExchange("bitget", "spot")))
	go m.kucoinFutures.Run(ctx, unionSymbols(m.store.SymbolsByExchange("kucoin", "futures"), m.trendStore.SymbolsByExchange("kucoin", "futures")))
	go m.kucoinSpot.Run(ctx, unionSymbols(m.store.SymbolsByExchange("kucoin", "spot"), m.trendStore.SymbolsByExchange("kucoin", "spot")))
	go m.hyperliquidFutures.Run(ctx, unionSymbols(m.store.SymbolsByExchange("hyperliquid", "futures"), m.trendStore.SymbolsByExchange("hyperliquid", "futures")))

	subCreated, err := m.nc.Subscribe(SubjectAlertCreated, m.handleCreated(ctx))
	if err != nil {
		return err
	}
	defer subCreated.Unsubscribe()

	subUpdated, err := m.nc.Subscribe(SubjectAlertUpdated, m.handleUpdated())
	if err != nil {
		return err
	}
	defer subUpdated.Unsubscribe()

	subDeleted, err := m.nc.Subscribe(SubjectAlertDeleted, m.handleDeleted())
	if err != nil {
		return err
	}
	defer subDeleted.Unsubscribe()

	subTrendCreated, err := m.nc.Subscribe(SubjectTrendCreated, m.handleTrendCreated(ctx))
	if err != nil {
		return err
	}
	defer subTrendCreated.Unsubscribe()

	subTrendUpdated, err := m.nc.Subscribe(SubjectTrendUpdated, m.handleTrendUpdated())
	if err != nil {
		return err
	}
	defer subTrendUpdated.Unsubscribe()

	subTrendDeleted, err := m.nc.Subscribe(SubjectTrendDeleted, m.handleTrendDeleted())
	if err != nil {
		return err
	}
	defer subTrendDeleted.Unsubscribe()

	<-ctx.Done()
	return nil
}

func (m *Manager) onTickHandler(exchange, market string) func(symbol string, price float64, ts time.Time) {
	return func(symbol string, price float64, ts time.Time) {
		triggered := m.detector.OnTick(exchange, market, symbol, price)
		for _, a := range triggered {
			go m.fireAndCleanup(a, price)
		}

		trendTriggered := m.trendDetector.OnTick(exchange, market, symbol, price, ts.Unix())
		for _, t := range trendTriggered {
			go m.fireAndCleanupTrend(t, price)
		}

		if len(triggered) > 0 || len(trendTriggered) > 0 {
			slog.Info("alert triggered", "symbol", symbol, "price", price,
				"price_count", len(triggered), "trend_count", len(trendTriggered))
		}
	}
}

func (m *Manager) fireAndCleanup(alert database.Alert, price float64) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := m.notifier.Fire(ctx, alert, price); err != nil {
		slog.Error("fire alert failed", "alert_id", alert.ID, "error", err)
		return
	}

	key, existed, last := m.store.Remove(alert.ID)
	if !existed {
		return
	}
	if last && !m.trendStore.HasSymbol(key.Exchange, key.Market, key.Symbol) {
		m.unsubscribeStream(key)
		m.detector.ForgetSymbol(key.Exchange, key.Market, key.Symbol)
	}
}

func (m *Manager) fireAndCleanupTrend(t detector.TrendTrigger, price float64) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := m.notifier.FireTrend(ctx, t.Alert, price, t.LineValue); err != nil {
		slog.Error("fire trend alert failed", "alert_id", t.Alert.ID, "error", err)
		return
	}

	key, existed, last := m.trendStore.Remove(t.Alert.ID)
	if !existed {
		return
	}
	m.trendDetector.Forget(t.Alert.ID)
	if last && !m.store.HasSymbol(key.Exchange, key.Market, key.Symbol) {
		m.unsubscribeStream(key)
		m.detector.ForgetSymbol(key.Exchange, key.Market, key.Symbol)
	}
}

func (m *Manager) handleCreated(ctx context.Context) func(*nats.Msg) {
	return func(msg *nats.Msg) {
		var e AlertCreatedEvent
		if err := json.Unmarshal(msg.Data, &e); err != nil {
			slog.Error("unmarshal created event", "error", err)
			return
		}
		alert := database.Alert{
			ID:       e.AlertID,
			UserID:   e.UserID,
			Exchange: e.Exchange,
			Market:   e.Market,
			Symbol:   e.Symbol,
			Price:    e.Price,
			Status:   database.StatusActive,
		}
		first := m.store.Add(alert)
		if !first {
			return
		}
		if m.trendStore.HasSymbol(e.Exchange, e.Market, e.Symbol) {
			return
		}
		m.subscribeSymbol(ctx, e.Exchange, e.Market, e.Symbol)
	}
}

func (m *Manager) handleUpdated() func(*nats.Msg) {
	return func(msg *nats.Msg) {
		var e AlertUpdatedEvent
		if err := json.Unmarshal(msg.Data, &e); err != nil {
			slog.Error("unmarshal updated event", "error", err)
			return
		}
		m.store.Update(database.Alert{
			ID:       e.AlertID,
			UserID:   e.UserID,
			Exchange: e.Exchange,
			Market:   e.Market,
			Symbol:   e.Symbol,
			Price:    e.Price,
			Status:   database.StatusActive,
		})
	}
}

func (m *Manager) handleDeleted() func(*nats.Msg) {
	return func(msg *nats.Msg) {
		var e AlertDeletedEvent
		if err := json.Unmarshal(msg.Data, &e); err != nil {
			slog.Error("unmarshal deleted event", "error", err)
			return
		}
		key, existed, last := m.store.Remove(e.AlertID)
		if !existed {
			return
		}
		if last && !m.trendStore.HasSymbol(key.Exchange, key.Market, key.Symbol) {
			m.unsubscribeStream(key)
			m.detector.ForgetSymbol(key.Exchange, key.Market, key.Symbol)
		}
	}
}

func (m *Manager) handleTrendCreated(ctx context.Context) func(*nats.Msg) {
	return func(msg *nats.Msg) {
		var e TrendUpsertEvent
		if err := json.Unmarshal(msg.Data, &e); err != nil {
			slog.Error("unmarshal trend created event", "error", err)
			return
		}
		alert := database.TrendAlert{
			ID:        e.AlertID,
			UserID:    e.UserID,
			Exchange:  e.Exchange,
			Market:    e.Market,
			Symbol:    e.Symbol,
			T1:        e.T1,
			P1:        e.P1,
			T2:        e.T2,
			P2:        e.P2,
			Direction: e.Direction,
			Status:    database.StatusActive,
		}
		first := m.trendStore.Add(alert)
		if !first {
			return
		}
		if m.store.HasSymbol(e.Exchange, e.Market, e.Symbol) {
			return
		}
		m.subscribeSymbol(ctx, e.Exchange, e.Market, e.Symbol)
	}
}

func (m *Manager) handleTrendUpdated() func(*nats.Msg) {
	return func(msg *nats.Msg) {
		var e TrendUpsertEvent
		if err := json.Unmarshal(msg.Data, &e); err != nil {
			slog.Error("unmarshal trend updated event", "error", err)
			return
		}
		alert := database.TrendAlert{
			ID:        e.AlertID,
			UserID:    e.UserID,
			Exchange:  e.Exchange,
			Market:    e.Market,
			Symbol:    e.Symbol,
			T1:        e.T1,
			P1:        e.P1,
			T2:        e.T2,
			P2:        e.P2,
			Direction: e.Direction,
			Status:    database.StatusActive,
		}
		if !m.trendStore.Update(alert) {
			return
		}
		m.trendDetector.Forget(e.AlertID)
	}
}

func (m *Manager) handleTrendDeleted() func(*nats.Msg) {
	return func(msg *nats.Msg) {
		var e TrendDeletedEvent
		if err := json.Unmarshal(msg.Data, &e); err != nil {
			slog.Error("unmarshal trend deleted event", "error", err)
			return
		}
		key, existed, last := m.trendStore.Remove(e.AlertID)
		if !existed {
			return
		}
		m.trendDetector.Forget(e.AlertID)
		if last && !m.store.HasSymbol(key.Exchange, key.Market, key.Symbol) {
			m.unsubscribeStream(key)
			m.detector.ForgetSymbol(key.Exchange, key.Market, key.Symbol)
		}
	}
}

func (m *Manager) subscribeSymbol(ctx context.Context, exchange, market, symbol string) {
	switch {
	case exchange == ExchangeBinance && market == MarketFutures:
		m.binanceFutures.AddSymbol(ctx, symbol)
	case exchange == ExchangeBybit && market == MarketLinear:
		m.bybitLinear.AddSymbol(ctx, symbol)
	case exchange == ExchangeOkx && market == MarketSwap:
		m.okxSwap.AddSymbol(ctx, symbol)
	case exchange == "binance" && market == "spot":
		m.binanceSpot.AddSymbol(ctx, symbol)
	case exchange == "bybit" && market == "spot":
		m.bybitSpot.AddSymbol(ctx, symbol)
	case exchange == "okx" && market == "spot":
		m.okxSpot.AddSymbol(ctx, symbol)
	case exchange == "gate" && market == "futures":
		m.gateFutures.AddSymbol(ctx, symbol)
	case exchange == "gate" && market == "spot":
		m.gateSpot.AddSymbol(ctx, symbol)
	case exchange == "aster" && market == "futures":
		m.asterFutures.AddSymbol(ctx, symbol)
	case exchange == "aster" && market == "spot":
		m.asterSpot.AddSymbol(ctx, symbol)
	case exchange == "bitget" && market == "futures":
		m.bitgetFutures.AddSymbol(ctx, symbol)
	case exchange == "bitget" && market == "spot":
		m.bitgetSpot.AddSymbol(ctx, symbol)
	case exchange == "kucoin" && market == "futures":
		m.kucoinFutures.AddSymbol(ctx, symbol)
	case exchange == "kucoin" && market == "spot":
		m.kucoinSpot.AddSymbol(ctx, symbol)
	case exchange == "hyperliquid" && market == "futures":
		m.hyperliquidFutures.AddSymbol(ctx, symbol)
	}
}

func (m *Manager) unsubscribeStream(key registry.SymbolKey) {
	switch {
	case key.Exchange == ExchangeBinance && key.Market == MarketFutures:
		m.binanceFutures.RemoveSymbol(key.Symbol)
	case key.Exchange == ExchangeBybit && key.Market == MarketLinear:
		m.bybitLinear.RemoveSymbol(key.Symbol)
	case key.Exchange == ExchangeOkx && key.Market == MarketSwap:
		m.okxSwap.RemoveSymbol(key.Symbol)
	case key.Exchange == "binance" && key.Market == "spot":
		m.binanceSpot.RemoveSymbol(key.Symbol)
	case key.Exchange == "bybit" && key.Market == "spot":
		m.bybitSpot.RemoveSymbol(key.Symbol)
	case key.Exchange == "okx" && key.Market == "spot":
		m.okxSpot.RemoveSymbol(key.Symbol)
	case key.Exchange == "gate" && key.Market == "futures":
		m.gateFutures.RemoveSymbol(key.Symbol)
	case key.Exchange == "gate" && key.Market == "spot":
		m.gateSpot.RemoveSymbol(key.Symbol)
	case key.Exchange == "aster" && key.Market == "futures":
		m.asterFutures.RemoveSymbol(key.Symbol)
	case key.Exchange == "aster" && key.Market == "spot":
		m.asterSpot.RemoveSymbol(key.Symbol)
	case key.Exchange == "bitget" && key.Market == "futures":
		m.bitgetFutures.RemoveSymbol(key.Symbol)
	case key.Exchange == "bitget" && key.Market == "spot":
		m.bitgetSpot.RemoveSymbol(key.Symbol)
	case key.Exchange == "kucoin" && key.Market == "futures":
		m.kucoinFutures.RemoveSymbol(key.Symbol)
	case key.Exchange == "kucoin" && key.Market == "spot":
		m.kucoinSpot.RemoveSymbol(key.Symbol)
	case key.Exchange == "hyperliquid" && key.Market == "futures":
		m.hyperliquidFutures.RemoveSymbol(key.Symbol)
	}
}

func unionSymbols(a, b []string) []string {
	if len(a) == 0 {
		return b
	}
	if len(b) == 0 {
		return a
	}
	seen := make(map[string]struct{}, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, s := range a {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	for _, s := range b {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
