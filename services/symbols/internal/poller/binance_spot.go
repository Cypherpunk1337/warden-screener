package poller

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"warden/exchange-clients/binance/spot"
	"warden/services/symbols/internal/database"
)

type BinanceSpotPoller struct {
	api          *spot.API
	repo         *database.BinanceSpotSymbolRepo
	nc           *nats.Conn
	pool         *pgxpool.Pool
	pollInterval time.Duration
	prevFutures  map[string]bool
}

func NewBinanceSpotPoller(api *spot.API, repo *database.BinanceSpotSymbolRepo, nc *nats.Conn, pool *pgxpool.Pool, pollInterval time.Duration) *BinanceSpotPoller {
	return &BinanceSpotPoller{
		api:          api,
		repo:         repo,
		nc:           nc,
		pool:         pool,
		pollInterval: pollInterval,
	}
}

func (p *BinanceSpotPoller) Run(ctx context.Context, ready *sync.WaitGroup) {
	p.poll(ctx)
	ready.Done()

	ticker := time.NewTicker(p.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.poll(ctx)
		}
	}
}

func (p *BinanceSpotPoller) poll(ctx context.Context) {
	slog.Info("binance spot: polling symbols")

	info, err := p.api.FetchExchangeInfo(ctx)
	if err != nil {
		slog.Error("binance spot: fetch exchange info", "error", err)
		return
	}

	var filtered []spot.SymbolInfo
	for _, s := range info.Symbols {
		if s.QuoteAsset == "USDT" {
			filtered = append(filtered, s)
		}
	}

	futuresAssets, err := database.GetFuturesBaseAssets(ctx, p.pool)
	if err != nil {
		slog.Error("binance spot: get futures base assets", "error", err)
		return
	}

	existing, err := p.repo.GetAll(ctx)
	if err != nil {
		slog.Error("binance spot: get all symbols", "error", err)
		return
	}

	firstRun := len(existing) == 0

	existingMap := make(map[string]database.BinanceSpotSymbol, len(existing))
	for _, s := range existing {
		existingMap[s.Symbol] = s
	}

	var toUpsert []database.BinanceSpotSymbol
	var events []SymbolEvent

	for _, s := range filtered {
		dbSymbol := database.BinanceSpotSymbol{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.BaseAsset,
			TickSize:  s.TickSize,
		}
		toUpsert = append(toUpsert, dbSymbol)

		if !firstRun {
			prev, exists := existingMap[s.Symbol]
			if !exists {
				events = append(events, SymbolEvent{
					Exchange:   "binance",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventListed,
					HasFutures: futuresAssets[s.BaseAsset],
				})
			} else if prev.TickSize != s.TickSize {
				events = append(events, SymbolEvent{
					Exchange:   "binance",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventTickSizeChanged,
					HasFutures: futuresAssets[s.BaseAsset],
				})
			} else if prev.Status != s.Status {
				events = append(events, SymbolEvent{
					Exchange:   "binance",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventStatusChanged,
					HasFutures: futuresAssets[s.BaseAsset],
				})
			} else if p.prevFutures != nil && p.prevFutures[s.BaseAsset] != futuresAssets[s.BaseAsset] {
				events = append(events, SymbolEvent{
					Exchange:   "binance",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventFuturesChanged,
					HasFutures: futuresAssets[s.BaseAsset],
				})
			}
		}

		delete(existingMap, s.Symbol)
	}

	if !firstRun {
		for _, s := range existingMap {
			if s.Status != "BREAK" {
				toUpsert = append(toUpsert, database.BinanceSpotSymbol{
					Symbol:    s.Symbol,
					Status:    "BREAK",
					BaseAsset: s.BaseAsset,
					TickSize:  s.TickSize,
				})
				events = append(events, SymbolEvent{
					Exchange:   "binance",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     "BREAK",
					TickSize:   s.TickSize,
					EventType:  EventDelisted,
					HasFutures: futuresAssets[s.BaseAsset],
				})
			}
		}
	}

	if len(toUpsert) > 0 {
		if err := p.repo.Upsert(ctx, toUpsert); err != nil {
			slog.Error("binance spot: upsert symbols", "error", err)
			return
		}
	}

	p.prevFutures = futuresAssets

	for _, e := range events {
		p.publish(ctx, e)
	}

	slog.Info("binance spot: poll complete", "total", len(toUpsert), "events", len(events))
}

func (p *BinanceSpotPoller) publish(ctx context.Context, event SymbolEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("binance spot: marshal event", "error", err)
		return
	}

	subject := "symbol.updated.binance.spot"
	backoff := time.Second
	for {
		if err := p.nc.Publish(subject, data); err == nil {
			return
		} else {
			slog.Warn("binance spot: publish failed, retrying", "symbol", event.Symbol, "error", err, "backoff", backoff)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > 60*time.Second {
			backoff = 60 * time.Second
		}
	}
}
