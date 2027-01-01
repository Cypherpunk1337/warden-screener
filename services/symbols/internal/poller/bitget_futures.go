package poller

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"warden/exchange-clients/bitget/futures"
	"warden/services/symbols/internal/database"
)

type BitgetFuturesPoller struct {
	api          *futures.API
	repo         *database.BitgetFuturesSymbolRepo
	nc           *nats.Conn
	pollInterval time.Duration
}

func NewBitgetFuturesPoller(api *futures.API, repo *database.BitgetFuturesSymbolRepo, nc *nats.Conn, pollInterval time.Duration) *BitgetFuturesPoller {
	return &BitgetFuturesPoller{
		api:          api,
		repo:         repo,
		nc:           nc,
		pollInterval: pollInterval,
	}
}

func (p *BitgetFuturesPoller) Run(ctx context.Context, ready *sync.WaitGroup) {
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

func (p *BitgetFuturesPoller) poll(ctx context.Context) {
	slog.Info("bitget futures: polling symbols")

	info, err := p.api.FetchSymbols(ctx)
	if err != nil {
		slog.Error("bitget futures: fetch symbols", "error", err)
		return
	}

	var filtered []futures.SymbolInfo
	for _, s := range info.Symbols {
		if s.QuoteCoin == "USDT" && s.SymbolType == "perpetual" {
			filtered = append(filtered, s)
		}
	}

	existing, err := p.repo.GetAll(ctx)
	if err != nil {
		slog.Error("bitget futures: get all symbols", "error", err)
		return
	}

	firstRun := len(existing) == 0

	existingMap := make(map[string]database.BitgetFuturesSymbol, len(existing))
	for _, s := range existing {
		existingMap[s.Symbol] = s
	}

	var toUpsert []database.BitgetFuturesSymbol
	var events []SymbolEvent

	for _, s := range filtered {
		dbSymbol := database.BitgetFuturesSymbol{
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
					MarketType: "futures",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseCoin,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventListed,
				})
			} else if prev.TickSize != s.TickSize {
				events = append(events, SymbolEvent{
					Exchange:   "bitget",
					MarketType: "futures",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseCoin,
					Status:     s.Status,
					TickSize:   s.TickSize,
					EventType:  EventTickSizeChanged,
				})
			} else if prev.Status != s.Status {
				events = append(events, SymbolEvent{
					Exchange:   "bitget",
					MarketType: "futures",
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
			if s.Status != "offline" {
				toUpsert = append(toUpsert, database.BitgetFuturesSymbol{
					Symbol:    s.Symbol,
					Status:    "offline",
					BaseAsset: s.BaseAsset,
					TickSize:  s.TickSize,
				})
				events = append(events, SymbolEvent{
					Exchange:   "bitget",
					MarketType: "futures",
					Symbol:     s.Symbol,
					BaseAsset:  s.BaseAsset,
					Status:     "offline",
					TickSize:   s.TickSize,
					EventType:  EventDelisted,
				})
			}
		}
	}

	if len(toUpsert) > 0 {
		if err := p.repo.Upsert(ctx, toUpsert); err != nil {
			slog.Error("bitget futures: upsert symbols", "error", err)
			return
		}
	}

	for _, e := range events {
		p.publish(ctx, e)
	}

	slog.Info("bitget futures: poll complete", "total", len(toUpsert), "events", len(events))
}

func (p *BitgetFuturesPoller) publish(ctx context.Context, event SymbolEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("bitget futures: marshal event", "error", err)
		return
	}

	subject := "symbol.updated.bitget.futures"
	backoff := time.Second
	for {
		if err := p.nc.Publish(subject, data); err == nil {
			return
		} else {
			slog.Warn("bitget futures: publish failed, retrying", "symbol", event.Symbol, "error", err, "backoff", backoff)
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
