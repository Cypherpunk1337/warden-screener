package poller

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"warden/exchange-clients/kucoin/futures"
	"warden/services/symbols/internal/database"
)

type KucoinFuturesPoller struct {
	api          *futures.API
	repo         *database.KucoinFuturesSymbolRepo
	nc           *nats.Conn
	pollInterval time.Duration
}

func NewKucoinFuturesPoller(api *futures.API, repo *database.KucoinFuturesSymbolRepo, nc *nats.Conn, pollInterval time.Duration) *KucoinFuturesPoller {
	return &KucoinFuturesPoller{
		api:          api,
		repo:         repo,
		nc:           nc,
		pollInterval: pollInterval,
	}
}

func (p *KucoinFuturesPoller) Run(ctx context.Context, ready *sync.WaitGroup) {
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

func (p *KucoinFuturesPoller) poll(ctx context.Context) {
	slog.Info("kucoin futures: polling symbols")

	info, err := p.api.FetchSymbols(ctx)
	if err != nil {
		slog.Error("kucoin futures: fetch symbols", "error", err)
		return
	}

	existing, err := p.repo.GetAll(ctx)
	if err != nil {
		slog.Error("kucoin futures: get all symbols", "error", err)
		return
	}

	firstRun := len(existing) == 0

	existingMap := make(map[string]database.KucoinFuturesSymbol, len(existing))
	for _, s := range existing {
		existingMap[s.Symbol] = s
	}

	var toUpsert []database.KucoinFuturesSymbol
	var events []SymbolEvent

	for _, s := range info.Symbols {
		dbSymbol := database.KucoinFuturesSymbol{
			Symbol:     s.Symbol,
			Status:     s.Status,
			BaseAsset:  s.Base,
			TickSize:   s.TickSize,
			Multiplier: s.Multiplier,
		}
		toUpsert = append(toUpsert, dbSymbol)

		if !firstRun {
			prev, exists := existingMap[s.Symbol]
			if !exists {
				events = append(events, SymbolEvent{
					Exchange:   "kucoin",
					MarketType: "futures",
					Symbol:     s.Symbol,
					BaseAsset:  s.Base,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventListed,
					Multiplier: s.Multiplier,
				})
			} else if prev.TickSize != s.TickSize {
				events = append(events, SymbolEvent{
					Exchange:   "kucoin",
					MarketType: "futures",
					Symbol:     s.Symbol,
					BaseAsset:  s.Base,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventTickSizeChanged,
					Multiplier: s.Multiplier,
				})
			} else if prev.Status != s.Status {
				events = append(events, SymbolEvent{
					Exchange:   "kucoin",
					MarketType: "futures",
					Symbol:     s.Symbol,
					BaseAsset:  s.Base,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventStatusChanged,
					Multiplier: s.Multiplier,
				})
			} else if prev.Multiplier != s.Multiplier {
				events = append(events, SymbolEvent{
					Exchange:   "kucoin",
					MarketType: "futures",
					Symbol:     s.Symbol,
					BaseAsset:  s.Base,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventMultiplierChanged,
					Multiplier: s.Multiplier,
				})
			}
		}

		delete(existingMap, s.Symbol)
	}

	if !firstRun {
		for _, s := range existingMap {
			if s.Status != "Closed" {
				toUpsert = append(toUpsert, database.KucoinFuturesSymbol{
					Symbol:     s.Symbol,
					Status:     "Closed",
					BaseAsset:  s.BaseAsset,
					TickSize:   s.TickSize,
					Multiplier: s.Multiplier,
				})
				events = append(events, SymbolEvent{
					Exchange:   "kucoin",
					MarketType: "futures",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     "Closed",
					TickSize:   s.TickSize,
					EventType:  EventDelisted,
					Multiplier: s.Multiplier,
				})
			}
		}
	}

	if len(toUpsert) > 0 {
		if err := p.repo.Upsert(ctx, toUpsert); err != nil {
			slog.Error("kucoin futures: upsert symbols", "error", err)
			return
		}
	}

	for _, e := range events {
		p.publish(ctx, e)
	}

	slog.Info("kucoin futures: poll complete", "total", len(toUpsert), "events", len(events))
}

func (p *KucoinFuturesPoller) publish(ctx context.Context, event SymbolEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("kucoin futures: marshal event", "error", err)
		return
	}

	subject := "symbol.updated.kucoin.futures"
	backoff := time.Second
	for {
		if err := p.nc.Publish(subject, data); err == nil {
			return
		} else {
			slog.Warn("kucoin futures: publish failed, retrying", "symbol", event.Symbol, "error", err, "backoff", backoff)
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
