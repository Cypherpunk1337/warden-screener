package poller

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"warden/exchange-clients/bitget/spot"
	"warden/services/symbols/internal/database"
)

type BitgetSpotPoller struct {
	api          *spot.API
	repo         *database.BitgetSpotSymbolRepo
	nc           *nats.Conn
	pool         *pgxpool.Pool
	pollInterval time.Duration
	prevFutures  map[string]bool
}

func NewBitgetSpotPoller(api *spot.API, repo *database.BitgetSpotSymbolRepo, nc *nats.Conn, pool *pgxpool.Pool, pollInterval time.Duration) *BitgetSpotPoller {
	return &BitgetSpotPoller{
		api:          api,
		repo:         repo,
		nc:           nc,
		pool:         pool,
		pollInterval: pollInterval,
	}
}

func (p *BitgetSpotPoller) Run(ctx context.Context, ready *sync.WaitGroup) {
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

func (p *BitgetSpotPoller) poll(ctx context.Context) {
	slog.Info("bitget spot: polling symbols")

	info, err := p.api.FetchSymbols(ctx)
	if err != nil {
		slog.Error("bitget spot: fetch symbols", "error", err)
		return
	}

	var filtered []spot.SymbolInfo
	for _, s := range info.Symbols {
		if s.QuoteCoin == "USDT" {
			filtered = append(filtered, s)
		}
	}

	futuresAssets, err := database.GetFuturesBaseAssets(ctx, p.pool)
	if err != nil {
		slog.Error("bitget spot: get futures base assets", "error", err)
		return
	}

	existing, err := p.repo.GetAll(ctx)
	if err != nil {
		slog.Error("bitget spot: get all symbols", "error", err)
		return
	}

	firstRun := len(existing) == 0

	existingMap := make(map[string]database.BitgetSpotSymbol, len(existing))
	for _, s := range existing {
		existingMap[s.Symbol] = s
	}

	var toUpsert []database.BitgetSpotSymbol
	var events []SymbolEvent

	for _, s := range filtered {
		dbSymbol := database.BitgetSpotSymbol{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.BaseCoin,
			TickSize:  s.TickSize,
		}
		toUpsert = append(toUpsert, dbSymbol)

		if !firstRun {
			prev, exists := existingMap[s.Symbol]
			if !exists {
				events = append(events, SymbolEvent{
					Exchange:   "bitget",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseCoin,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventListed,
					HasFutures: futuresAssets[s.BaseCoin],
				})
			} else if prev.TickSize != s.TickSize {
				events = append(events, SymbolEvent{
					Exchange:   "bitget",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseCoin,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventTickSizeChanged,
					HasFutures: futuresAssets[s.BaseCoin],
				})
			} else if prev.Status != s.Status {
				events = append(events, SymbolEvent{
					Exchange:   "bitget",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseCoin,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventStatusChanged,
					HasFutures: futuresAssets[s.BaseCoin],
				})
			} else if p.prevFutures != nil && p.prevFutures[s.BaseCoin] != futuresAssets[s.BaseCoin] {
				events = append(events, SymbolEvent{
					Exchange:   "bitget",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseCoin,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventFuturesChanged,
					HasFutures: futuresAssets[s.BaseCoin],
				})
			}
		}

		delete(existingMap, s.Symbol)
	}

	if !firstRun {
		for _, s := range existingMap {
			if s.Status != "offline" {
				toUpsert = append(toUpsert, database.BitgetSpotSymbol{
					Symbol:    s.Symbol,
					Status:    "offline",
					BaseAsset: s.BaseAsset,
					TickSize:  s.TickSize,
				})
				events = append(events, SymbolEvent{
					Exchange:   "bitget",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     "offline",
					TickSize:   s.TickSize,
					EventType:  EventDelisted,
					HasFutures: futuresAssets[s.BaseAsset],
				})
			}
		}
	}

	if len(toUpsert) > 0 {
		if err := p.repo.Upsert(ctx, toUpsert); err != nil {
			slog.Error("bitget spot: upsert symbols", "error", err)
			return
		}
	}

	p.prevFutures = futuresAssets

	for _, e := range events {
		p.publish(ctx, e)
	}

	slog.Info("bitget spot: poll complete", "total", len(toUpsert), "events", len(events))
}

func (p *BitgetSpotPoller) publish(ctx context.Context, event SymbolEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("bitget spot: marshal event", "error", err)
		return
	}

	subject := "symbol.updated.bitget.spot"
	backoff := time.Second
	for {
		if err := p.nc.Publish(subject, data); err == nil {
			return
		} else {
			slog.Warn("bitget spot: publish failed, retrying", "symbol", event.Symbol, "error", err, "backoff", backoff)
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
