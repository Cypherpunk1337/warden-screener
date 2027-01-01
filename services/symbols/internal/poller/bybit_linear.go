package poller

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"warden/exchange-clients/bybit/linear"
	"warden/services/symbols/internal/database"
)

type BybitLinearPoller struct {
	api          *linear.API
	repo         *database.BybitLinearSymbolRepo
	nc           *nats.Conn
	pollInterval time.Duration
}

func NewBybitLinearPoller(api *linear.API, repo *database.BybitLinearSymbolRepo, nc *nats.Conn, pollInterval time.Duration) *BybitLinearPoller {
	return &BybitLinearPoller{
		api:          api,
		repo:         repo,
		nc:           nc,
		pollInterval: pollInterval,
	}
}

func (p *BybitLinearPoller) Run(ctx context.Context, ready *sync.WaitGroup) {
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

func (p *BybitLinearPoller) poll(ctx context.Context) {
	slog.Info("bybit linear: polling symbols")

	info, err := p.api.FetchInstruments(ctx)
	if err != nil {
		slog.Error("bybit linear: fetch instruments", "error", err)
		return
	}

	var filtered []linear.SymbolInfo
	for _, s := range info.Symbols {
		if s.QuoteCoin == "USDT" && s.ContractType == "LinearPerpetual" {
			filtered = append(filtered, s)
		}
	}

	existing, err := p.repo.GetAll(ctx)
	if err != nil {
		slog.Error("bybit linear: get all symbols", "error", err)
		return
	}

	firstRun := len(existing) == 0

	existingMap := make(map[string]database.BybitLinearSymbol, len(existing))
	for _, s := range existing {
		existingMap[s.Symbol] = s
	}

	var toUpsert []database.BybitLinearSymbol
	var events []SymbolEvent

	for _, s := range filtered {
		dbSymbol := database.BybitLinearSymbol{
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
					Exchange:   "bybit",
					MarketType: "linear",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseCoin,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventListed,
				})
			} else if prev.TickSize != s.TickSize {
				events = append(events, SymbolEvent{
					Exchange:   "bybit",
					MarketType: "linear",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseCoin,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventTickSizeChanged,
				})
			} else if prev.Status != s.Status {
				events = append(events, SymbolEvent{
					Exchange:   "bybit",
					MarketType: "linear",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseCoin,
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
			if s.Status != "Closed" {
				toUpsert = append(toUpsert, database.BybitLinearSymbol{
					Symbol:    s.Symbol,
					Status:    "Closed",
					BaseAsset: s.BaseAsset,
					TickSize:  s.TickSize,
				})
				events = append(events, SymbolEvent{
					Exchange:   "bybit",
					MarketType: "linear",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     "Closed",
					TickSize:   s.TickSize,
					EventType:  EventDelisted,
				})
			}
		}
	}

	if len(toUpsert) > 0 {
		if err := p.repo.Upsert(ctx, toUpsert); err != nil {
			slog.Error("bybit linear: upsert symbols", "error", err)
			return
		}
	}

	for _, e := range events {
		p.publish(ctx, e)
	}

	slog.Info("bybit linear: poll complete", "total", len(toUpsert), "events", len(events))
}

func (p *BybitLinearPoller) publish(ctx context.Context, event SymbolEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("bybit linear: marshal event", "error", err)
		return
	}

	subject := "symbol.updated.bybit.linear"
	backoff := time.Second
	for {
		if err := p.nc.Publish(subject, data); err == nil {
			return
		} else {
			slog.Warn("bybit linear: publish failed, retrying", "symbol", event.Symbol, "error", err, "backoff", backoff)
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
