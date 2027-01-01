package poller

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"warden/exchange-clients/gate/futures"
	"warden/services/symbols/internal/database"
)

type GateFuturesPoller struct {
	api          *futures.API
	repo         *database.GateFuturesSymbolRepo
	nc           *nats.Conn
	pollInterval time.Duration
}

func NewGateFuturesPoller(api *futures.API, repo *database.GateFuturesSymbolRepo, nc *nats.Conn, pollInterval time.Duration) *GateFuturesPoller {
	return &GateFuturesPoller{
		api:          api,
		repo:         repo,
		nc:           nc,
		pollInterval: pollInterval,
	}
}

func (p *GateFuturesPoller) Run(ctx context.Context, ready *sync.WaitGroup) {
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

func (p *GateFuturesPoller) poll(ctx context.Context) {
	slog.Info("gate futures: polling symbols")

	info, err := p.api.FetchSymbols(ctx)
	if err != nil {
		slog.Error("gate futures: fetch symbols", "error", err)
		return
	}

	var filtered []futures.SymbolInfo
	for _, s := range info.Symbols {
		if !s.InDelisting {
			filtered = append(filtered, s)
		}
	}

	existing, err := p.repo.GetAll(ctx)
	if err != nil {
		slog.Error("gate futures: get all symbols", "error", err)
		return
	}

	firstRun := len(existing) == 0

	existingMap := make(map[string]database.GateFuturesSymbol, len(existing))
	for _, s := range existing {
		existingMap[s.Symbol] = s
	}

	var toUpsert []database.GateFuturesSymbol
	var events []SymbolEvent

	for _, s := range filtered {
		dbSymbol := database.GateFuturesSymbol{
			Symbol:           s.Symbol,
			Status:           s.Status,
			BaseAsset:        s.Base,
			TickSize:         s.TickSize,
			QuantoMultiplier: s.QuantoMultiplier,
		}
		toUpsert = append(toUpsert, dbSymbol)

		if !firstRun {
			prev, exists := existingMap[s.Symbol]
			if !exists {
				events = append(events, SymbolEvent{
					Exchange:         "gate",
					MarketType:       "futures",
					Symbol:           s.Symbol,
					BaseAsset:        s.Base,
					Status:           s.Status,
					TickSize:         s.TickSize,
					EventType:        EventListed,
					QuantoMultiplier: s.QuantoMultiplier,
				})
			} else if prev.TickSize != s.TickSize {
				events = append(events, SymbolEvent{
					Exchange:         "gate",
					MarketType:       "futures",
					Symbol:           s.Symbol,
					BaseAsset:        s.Base,
					Status:           s.Status,
					TickSize:         s.TickSize,
					EventType:        EventTickSizeChanged,
					QuantoMultiplier: s.QuantoMultiplier,
				})
			} else if prev.Status != s.Status {
				events = append(events, SymbolEvent{
					Exchange:         "gate",
					MarketType:       "futures",
					Symbol:           s.Symbol,
					BaseAsset:        s.Base,
					Status:           s.Status,
					TickSize:         s.TickSize,
					EventType:        EventStatusChanged,
					QuantoMultiplier: s.QuantoMultiplier,
				})
			} else if prev.QuantoMultiplier != s.QuantoMultiplier {
				events = append(events, SymbolEvent{
					Exchange:         "gate",
					MarketType:       "futures",
					Symbol:           s.Symbol,
					BaseAsset:        s.Base,
					Status:           s.Status,
					TickSize:         s.TickSize,
					EventType:        EventMultiplierChanged,
					QuantoMultiplier: s.QuantoMultiplier,
				})
			}
		}

		delete(existingMap, s.Symbol)
	}

	if !firstRun {
		for _, s := range existingMap {
			if s.Status != "delisting" {
				toUpsert = append(toUpsert, database.GateFuturesSymbol{
					Symbol:           s.Symbol,
					Status:           "delisting",
					BaseAsset:        s.BaseAsset,
					TickSize:         s.TickSize,
					QuantoMultiplier: s.QuantoMultiplier,
				})
				events = append(events, SymbolEvent{
					Exchange:         "gate",
					MarketType:       "futures",
					Symbol:           s.Symbol,
					BaseAsset:        s.BaseAsset,
					Status:           "delisting",
					TickSize:         s.TickSize,
					EventType:        EventDelisted,
					QuantoMultiplier: s.QuantoMultiplier,
				})
			}
		}
	}

	if len(toUpsert) > 0 {
		if err := p.repo.Upsert(ctx, toUpsert); err != nil {
			slog.Error("gate futures: upsert symbols", "error", err)
			return
		}
	}

	for _, e := range events {
		p.publish(ctx, e)
	}

	slog.Info("gate futures: poll complete", "total", len(toUpsert), "events", len(events))
}

func (p *GateFuturesPoller) publish(ctx context.Context, event SymbolEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("gate futures: marshal event", "error", err)
		return
	}

	subject := "symbol.updated.gate.futures"
	backoff := time.Second
	for {
		if err := p.nc.Publish(subject, data); err == nil {
			return
		} else {
			slog.Warn("gate futures: publish failed, retrying", "symbol", event.Symbol, "error", err, "backoff", backoff)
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
