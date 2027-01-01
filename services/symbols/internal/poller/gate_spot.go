package poller

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"warden/exchange-clients/gate/spot"
	"warden/services/symbols/internal/database"
)

type GateSpotPoller struct {
	api          *spot.API
	repo         *database.GateSpotSymbolRepo
	nc           *nats.Conn
	pool         *pgxpool.Pool
	pollInterval time.Duration
	prevFutures  map[string]bool
}

func NewGateSpotPoller(api *spot.API, repo *database.GateSpotSymbolRepo, nc *nats.Conn, pool *pgxpool.Pool, pollInterval time.Duration) *GateSpotPoller {
	return &GateSpotPoller{
		api:          api,
		repo:         repo,
		nc:           nc,
		pool:         pool,
		pollInterval: pollInterval,
	}
}

func (p *GateSpotPoller) Run(ctx context.Context, ready *sync.WaitGroup) {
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

func (p *GateSpotPoller) poll(ctx context.Context) {
	slog.Info("gate spot: polling symbols")

	info, err := p.api.FetchSymbols(ctx)
	if err != nil {
		slog.Error("gate spot: fetch symbols", "error", err)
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
		slog.Error("gate spot: get futures base assets", "error", err)
		return
	}

	existing, err := p.repo.GetAll(ctx)
	if err != nil {
		slog.Error("gate spot: get all symbols", "error", err)
		return
	}

	firstRun := len(existing) == 0

	existingMap := make(map[string]database.GateSpotSymbol, len(existing))
	for _, s := range existing {
		existingMap[s.Symbol] = s
	}

	var toUpsert []database.GateSpotSymbol
	var events []SymbolEvent

	for _, s := range filtered {
		dbSymbol := database.GateSpotSymbol{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.Base,
			TickSize:  s.TickSize,
		}
		toUpsert = append(toUpsert, dbSymbol)

		if !firstRun {
			prev, exists := existingMap[s.Symbol]
			if !exists {
				events = append(events, SymbolEvent{
					Exchange:   "gate",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.Base,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventListed,
					HasFutures: futuresAssets[s.Base],
				})
			} else if prev.TickSize != s.TickSize {
				events = append(events, SymbolEvent{
					Exchange:   "gate",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.Base,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventTickSizeChanged,
					HasFutures: futuresAssets[s.Base],
				})
			} else if prev.Status != s.Status {
				events = append(events, SymbolEvent{
					Exchange:   "gate",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.Base,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventStatusChanged,
					HasFutures: futuresAssets[s.Base],
				})
			} else if p.prevFutures != nil && p.prevFutures[s.Base] != futuresAssets[s.Base] {
				events = append(events, SymbolEvent{
					Exchange:   "gate",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.Base,
					Status:     s.Status,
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
			if s.Status != "untradable" {
				toUpsert = append(toUpsert, database.GateSpotSymbol{
					Symbol:    s.Symbol,
					Status:    "untradable",
					BaseAsset: s.BaseAsset,
					TickSize:  s.TickSize,
				})
				events = append(events, SymbolEvent{
					Exchange:   "gate",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     "untradable",
					TickSize:   s.TickSize,
					EventType:  EventDelisted,
					HasFutures: futuresAssets[s.BaseAsset],
				})
			}
		}
	}

	if len(toUpsert) > 0 {
		if err := p.repo.Upsert(ctx, toUpsert); err != nil {
			slog.Error("gate spot: upsert symbols", "error", err)
			return
		}
	}

	p.prevFutures = futuresAssets

	for _, e := range events {
		p.publish(ctx, e)
	}

	slog.Info("gate spot: poll complete", "total", len(toUpsert), "events", len(events))
}

func (p *GateSpotPoller) publish(ctx context.Context, event SymbolEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("gate spot: marshal event", "error", err)
		return
	}

	subject := "symbol.updated.gate.spot"
	backoff := time.Second
	for {
		if err := p.nc.Publish(subject, data); err == nil {
			return
		} else {
			slog.Warn("gate spot: publish failed, retrying", "symbol", event.Symbol, "error", err, "backoff", backoff)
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
