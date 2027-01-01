package poller

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"warden/exchange-clients/hyperliquid/futures"
	"warden/services/symbols/internal/database"
)

type HyperliquidFuturesPoller struct {
	api          *futures.API
	repo         *database.HyperliquidFuturesSymbolRepo
	nc           *nats.Conn
	pollInterval time.Duration
}

func NewHyperliquidFuturesPoller(api *futures.API, repo *database.HyperliquidFuturesSymbolRepo, nc *nats.Conn, pollInterval time.Duration) *HyperliquidFuturesPoller {
	return &HyperliquidFuturesPoller{
		api:          api,
		repo:         repo,
		nc:           nc,
		pollInterval: pollInterval,
	}
}

func (p *HyperliquidFuturesPoller) Run(ctx context.Context, ready *sync.WaitGroup) {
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

func (p *HyperliquidFuturesPoller) poll(ctx context.Context) {
	slog.Info("hyperliquid futures: polling symbols")

	info, err := p.api.FetchSymbols(ctx)
	if err != nil {
		slog.Error("hyperliquid futures: fetch symbols", "error", err)
		return
	}

	existing, err := p.repo.GetAll(ctx)
	if err != nil {
		slog.Error("hyperliquid futures: get all symbols", "error", err)
		return
	}

	firstRun := len(existing) == 0

	existingMap := make(map[string]database.HyperliquidFuturesSymbol, len(existing))
	for _, s := range existing {
		existingMap[s.Symbol] = s
	}

	var toUpsert []database.HyperliquidFuturesSymbol
	var events []SymbolEvent

	for _, s := range info.Symbols {
		toUpsert = append(toUpsert, database.HyperliquidFuturesSymbol{
			Symbol:    s.Symbol,
			Status:    s.Status,
			BaseAsset: s.Base,
			TickSize:  s.TickSize,
		})

		if !firstRun {
			prev, exists := existingMap[s.Symbol]
			switch {
			case !exists:
				events = append(events, hyperliquidEvent(s.Symbol, s.Base, s.Status, s.TickSize, EventListed))
			case prev.TickSize != s.TickSize:
				events = append(events, hyperliquidEvent(s.Symbol, s.Base, s.Status, s.TickSize, EventTickSizeChanged))
			case prev.Status != s.Status:
				eventType := EventStatusChanged
				if s.Status == futures.StatusDelisted {
					eventType = EventDelisted
				}
				events = append(events, hyperliquidEvent(s.Symbol, s.Base, s.Status, s.TickSize, eventType))
			}
		}

		delete(existingMap, s.Symbol)
	}

	if !firstRun {
		for _, s := range existingMap {
			if s.Status == futures.StatusDelisted {
				continue
			}
			toUpsert = append(toUpsert, database.HyperliquidFuturesSymbol{
				Symbol:    s.Symbol,
				Status:    futures.StatusDelisted,
				BaseAsset: s.BaseAsset,
				TickSize:  s.TickSize,
			})
			events = append(events, hyperliquidEvent(s.Symbol, s.BaseAsset, futures.StatusDelisted, s.TickSize, EventDelisted))
		}
	}

	if len(toUpsert) > 0 {
		if err := p.repo.Upsert(ctx, toUpsert); err != nil {
			slog.Error("hyperliquid futures: upsert symbols", "error", err)
			return
		}
	}

	for _, e := range events {
		p.publish(ctx, e)
	}

	slog.Info("hyperliquid futures: poll complete", "total", len(toUpsert), "events", len(events))
}

func hyperliquidEvent(symbol, baseAsset, status, tickSize string, eventType EventType) SymbolEvent {
	return SymbolEvent{
		Exchange:   "hyperliquid",
		MarketType: "futures",
		Symbol:     symbol,
		BaseAsset:  baseAsset,
		Status:     status,
		TickSize:   tickSize,
		EventType:  eventType,
	}
}

func (p *HyperliquidFuturesPoller) publish(ctx context.Context, event SymbolEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("hyperliquid futures: marshal event", "error", err)
		return
	}

	subject := "symbol.updated.hyperliquid.futures"
	backoff := time.Second
	for {
		if err := p.nc.Publish(subject, data); err == nil {
			return
		} else {
			slog.Warn("hyperliquid futures: publish failed, retrying", "symbol", event.Symbol, "error", err, "backoff", backoff)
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
