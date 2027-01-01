package poller

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"warden/exchange-clients/kucoin/spot"
	"warden/services/symbols/internal/database"
)

type KucoinSpotPoller struct {
	api          *spot.API
	repo         *database.KucoinSpotSymbolRepo
	nc           *nats.Conn
	pool         *pgxpool.Pool
	pollInterval time.Duration
	prevFutures  map[string]bool
}

func NewKucoinSpotPoller(api *spot.API, repo *database.KucoinSpotSymbolRepo, nc *nats.Conn, pool *pgxpool.Pool, pollInterval time.Duration) *KucoinSpotPoller {
	return &KucoinSpotPoller{
		api:          api,
		repo:         repo,
		nc:           nc,
		pool:         pool,
		pollInterval: pollInterval,
	}
}

func (p *KucoinSpotPoller) Run(ctx context.Context, ready *sync.WaitGroup) {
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

func (p *KucoinSpotPoller) poll(ctx context.Context) {
	slog.Info("kucoin spot: polling symbols")

	info, err := p.api.FetchSymbols(ctx)
	if err != nil {
		slog.Error("kucoin spot: fetch symbols", "error", err)
		return
	}

	var filtered []spot.SymbolInfo
	for _, s := range info.Symbols {
		if s.Quote == "USDT" {
			filtered = append(filtered, s)
		}
	}

	futuresAssets, err := database.GetFuturesBaseAssets(ctx, p.pool)
	if err != nil {
		slog.Error("kucoin spot: get futures base assets", "error", err)
		return
	}

	existing, err := p.repo.GetAll(ctx)
	if err != nil {
		slog.Error("kucoin spot: get all symbols", "error", err)
		return
	}

	firstRun := len(existing) == 0

	existingMap := make(map[string]database.KucoinSpotSymbol, len(existing))
	for _, s := range existing {
		existingMap[s.Symbol] = s
	}

	var toUpsert []database.KucoinSpotSymbol
	var events []SymbolEvent

	for _, s := range filtered {
		status := "not_trading"
		if s.Trading {
			status = "trading"
		}

		dbSymbol := database.KucoinSpotSymbol{
			Symbol:    s.Symbol,
			Status:    status,
			BaseAsset: s.Base,
			TickSize:  s.TickSize,
		}
		toUpsert = append(toUpsert, dbSymbol)

		if !firstRun {
			prev, exists := existingMap[s.Symbol]
			if !exists {
				events = append(events, SymbolEvent{
					Exchange:   "kucoin",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.Base,
					Status:     status,
					TickSize:   s.TickSize,
					EventType:  EventListed,
					HasFutures: futuresAssets[s.Base],
				})
			} else if prev.TickSize != s.TickSize {
				events = append(events, SymbolEvent{
					Exchange:   "kucoin",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.Base,
					Status:     status,
					TickSize:   s.TickSize,
					EventType:  EventTickSizeChanged,
					HasFutures: futuresAssets[s.Base],
				})
			} else if prev.Status != status {
				events = append(events, SymbolEvent{
					Exchange:   "kucoin",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.Base,
					Status:     status,
					TickSize:   s.TickSize,
					EventType:  EventStatusChanged,
					HasFutures: futuresAssets[s.Base],
				})
			} else if p.prevFutures != nil && p.prevFutures[s.Base] != futuresAssets[s.Base] {
				events = append(events, SymbolEvent{
					Exchange:   "kucoin",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.Base,
					Status:     status,
					TickSize:   s.TickSize,
					EventType:  EventFuturesChanged,
					HasFutures: futuresAssets[s.Base],
				})
			}
		}

		delete(existingMap, s.Symbol)
	}

	if !firstRun {
		for _, s := range existingMap {
			if s.Status != "not_trading" {
				toUpsert = append(toUpsert, database.KucoinSpotSymbol{
					Symbol:    s.Symbol,
					Status:    "not_trading",
					BaseAsset: s.BaseAsset,
					TickSize:  s.TickSize,
				})
				events = append(events, SymbolEvent{
					Exchange:   "kucoin",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     "not_trading",
					TickSize:   s.TickSize,
					EventType:  EventDelisted,
					HasFutures: futuresAssets[s.BaseAsset],
				})
			}
		}
	}

	if len(toUpsert) > 0 {
		if err := p.repo.Upsert(ctx, toUpsert); err != nil {
			slog.Error("kucoin spot: upsert symbols", "error", err)
			return
		}
	}

	p.prevFutures = futuresAssets

	for _, e := range events {
		p.publish(ctx, e)
	}

	slog.Info("kucoin spot: poll complete", "total", len(toUpsert), "events", len(events))
}

func (p *KucoinSpotPoller) publish(ctx context.Context, event SymbolEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("kucoin spot: marshal event", "error", err)
		return
	}

	subject := "symbol.updated.kucoin.spot"
	backoff := time.Second
	for {
		if err := p.nc.Publish(subject, data); err == nil {
			return
		} else {
			slog.Warn("kucoin spot: publish failed, retrying", "symbol", event.Symbol, "error", err, "backoff", backoff)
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
