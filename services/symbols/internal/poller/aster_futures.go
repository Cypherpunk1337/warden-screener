package poller

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"warden/exchange-clients/aster/futures"
	"warden/services/symbols/internal/database"
)

type AsterFuturesPoller struct {
	api          *futures.API
	repo         *database.AsterFuturesSymbolRepo
	nc           *nats.Conn
	pollInterval time.Duration
}

func NewAsterFuturesPoller(api *futures.API, repo *database.AsterFuturesSymbolRepo, nc *nats.Conn, pollInterval time.Duration) *AsterFuturesPoller {
	return &AsterFuturesPoller{
		api:          api,
		repo:         repo,
		nc:           nc,
		pollInterval: pollInterval,
	}
}

func (p *AsterFuturesPoller) Run(ctx context.Context, ready *sync.WaitGroup) {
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

func (p *AsterFuturesPoller) poll(ctx context.Context) {
	slog.Info("aster futures: polling symbols")

	info, err := p.api.FetchExchangeInfo(ctx)
	if err != nil {
		slog.Error("aster futures: fetch exchange info", "error", err)
		return
	}

	var filtered []futures.SymbolInfo
	for _, s := range info.Symbols {
		if s.QuoteAsset == "USDT" && s.ContractType == "PERPETUAL" {
			filtered = append(filtered, s)
		}
	}

	existing, err := p.repo.GetAll(ctx)
	if err != nil {
		slog.Error("aster futures: get all symbols", "error", err)
		return
	}

	firstRun := len(existing) == 0

	existingMap := make(map[string]database.AsterFuturesSymbol, len(existing))
	for _, s := range existing {
		existingMap[s.Symbol] = s
	}

	var toUpsert []database.AsterFuturesSymbol
	var events []SymbolEvent

	for _, s := range filtered {
		dbSymbol := database.AsterFuturesSymbol{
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
					Exchange:   "aster",
					MarketType: "futures",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventListed,
				})
			} else if prev.TickSize != s.TickSize {
				events = append(events, SymbolEvent{
					Exchange:   "aster",
					MarketType: "futures",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventTickSizeChanged,
				})
			} else if prev.Status != s.Status {
				events = append(events, SymbolEvent{
					Exchange:   "aster",
					MarketType: "futures",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventStatusChanged,
				})
			}
		}

		delete(existingMap, s.Symbol)
	}

	if !firstRun {
		for _, s := range existingMap {
			if s.Status != "SETTLING" {
				toUpsert = append(toUpsert, database.AsterFuturesSymbol{
					Symbol:    s.Symbol,
					Status:    "SETTLING",
					BaseAsset: s.BaseAsset,
					TickSize:  s.TickSize,
				})
				events = append(events, SymbolEvent{
					Exchange:   "aster",
					MarketType: "futures",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     "SETTLING",
					TickSize:   s.TickSize,
					EventType:  EventDelisted,
				})
			}
		}
	}

	if len(toUpsert) > 0 {
		if err := p.repo.Upsert(ctx, toUpsert); err != nil {
			slog.Error("aster futures: upsert symbols", "error", err)
			return
		}
	}

	for _, e := range events {
		p.publish(ctx, e)
	}

	slog.Info("aster futures: poll complete", "total", len(toUpsert), "events", len(events))
}

func (p *AsterFuturesPoller) publish(ctx context.Context, event SymbolEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("aster futures: marshal event", "error", err)
		return
	}

	subject := "symbol.updated.aster.futures"
	backoff := time.Second
	for {
		if err := p.nc.Publish(subject, data); err == nil {
			return
		} else {
			slog.Warn("aster futures: publish failed, retrying", "symbol", event.Symbol, "error", err, "backoff", backoff)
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
