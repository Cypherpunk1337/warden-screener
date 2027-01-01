package poller

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"warden/exchange-clients/okx/spot"
	"warden/services/symbols/internal/database"
)

type OkxSpotPoller struct {
	api          *spot.API
	repo         *database.OkxSpotSymbolRepo
	nc           *nats.Conn
	pool         *pgxpool.Pool
	pollInterval time.Duration
	prevFutures  map[string]bool
}

func NewOkxSpotPoller(api *spot.API, repo *database.OkxSpotSymbolRepo, nc *nats.Conn, pool *pgxpool.Pool, pollInterval time.Duration) *OkxSpotPoller {
	return &OkxSpotPoller{
		api:          api,
		repo:         repo,
		nc:           nc,
		pool:         pool,
		pollInterval: pollInterval,
	}
}

func (p *OkxSpotPoller) Run(ctx context.Context, ready *sync.WaitGroup) {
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

func (p *OkxSpotPoller) poll(ctx context.Context) {
	slog.Info("okx spot: polling symbols")

	info, err := p.api.FetchInstruments(ctx)
	if err != nil {
		slog.Error("okx spot: fetch instruments", "error", err)
		return
	}

	var filtered []spot.SymbolInfo
	for _, s := range info.Symbols {
		if s.QuoteCcy == "USDT" {
			filtered = append(filtered, s)
		}
	}

	futuresAssets, err := database.GetFuturesBaseAssets(ctx, p.pool)
	if err != nil {
		slog.Error("okx spot: get futures base assets", "error", err)
		return
	}

	existing, err := p.repo.GetAll(ctx)
	if err != nil {
		slog.Error("okx spot: get all symbols", "error", err)
		return
	}

	firstRun := len(existing) == 0

	existingMap := make(map[string]database.OkxSpotSymbol, len(existing))
	for _, s := range existing {
		existingMap[s.Symbol] = s
	}

	var toUpsert []database.OkxSpotSymbol
	var events []SymbolEvent

	for _, s := range filtered {
		dbSymbol := database.OkxSpotSymbol{
			Symbol:    s.InstID,
			Status:    s.State,
			BaseAsset: s.BaseCcy,
			TickSize:  s.TickSz,
		}
		toUpsert = append(toUpsert, dbSymbol)

		if !firstRun {
			prev, exists := existingMap[s.InstID]
			if !exists {
				events = append(events, SymbolEvent{
					Exchange:   "okx",
					MarketType: "spot",
					Symbol:     s.InstID,
					BaseAsset:  s.BaseCcy,
					Status:     s.State,
					TickSize:   s.TickSz,
					EventType:  EventListed,
					HasFutures: futuresAssets[s.BaseCcy],
				})
			} else if prev.TickSize != s.TickSz {
				events = append(events, SymbolEvent{
					Exchange:   "okx",
					MarketType: "spot",
					Symbol:     s.InstID,
					BaseAsset:  s.BaseCcy,
					Status:     s.State,
					TickSize:   s.TickSz,
					EventType:  EventTickSizeChanged,
					HasFutures: futuresAssets[s.BaseCcy],
				})
			} else if prev.Status != s.State {
				events = append(events, SymbolEvent{
					Exchange:   "okx",
					MarketType: "spot",
					Symbol:     s.InstID,
					BaseAsset:  s.BaseCcy,
					Status:     s.State,
					TickSize:   s.TickSz,
					EventType:  EventStatusChanged,
					HasFutures: futuresAssets[s.BaseCcy],
				})
			} else if p.prevFutures != nil && p.prevFutures[s.BaseCcy] != futuresAssets[s.BaseCcy] {
				events = append(events, SymbolEvent{
					Exchange:   "okx",
					MarketType: "spot",
					Symbol:     s.InstID,
					BaseAsset:  s.BaseCcy,
					Status:     s.State,
					TickSize:   s.TickSz,
					EventType:  EventFuturesChanged,
					HasFutures: futuresAssets[s.BaseCcy],
				})
			}
		}

		delete(existingMap, s.InstID)
	}

	if !firstRun {
		for _, s := range existingMap {
			if s.Status != "Closed" {
				toUpsert = append(toUpsert, database.OkxSpotSymbol{
					Symbol:    s.Symbol,
					Status:    "Closed",
					BaseAsset: s.BaseAsset,
					TickSize:  s.TickSize,
				})
				events = append(events, SymbolEvent{
					Exchange:   "okx",
					MarketType: "spot",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     "Closed",
					TickSize:   s.TickSize,
					EventType:  EventDelisted,
					HasFutures: futuresAssets[s.BaseAsset],
				})
			}
		}
	}

	if len(toUpsert) > 0 {
		if err := p.repo.Upsert(ctx, toUpsert); err != nil {
			slog.Error("okx spot: upsert symbols", "error", err)
			return
		}
	}

	p.prevFutures = futuresAssets

	for _, e := range events {
		p.publish(ctx, e)
	}

	slog.Info("okx spot: poll complete", "total", len(toUpsert), "events", len(events))
}

func (p *OkxSpotPoller) publish(ctx context.Context, event SymbolEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("okx spot: marshal event", "error", err)
		return
	}

	subject := "symbol.updated.okx.spot"
	backoff := time.Second
	for {
		if err := p.nc.Publish(subject, data); err == nil {
			return
		} else {
			slog.Warn("okx spot: publish failed, retrying", "symbol", event.Symbol, "error", err, "backoff", backoff)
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
