package poller

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"warden/exchange-clients/okx/swap"
	"warden/services/symbols/internal/database"
)

type OkxSwapPoller struct {
	api          *swap.API
	repo         *database.OkxSwapSymbolRepo
	nc           *nats.Conn
	pollInterval time.Duration
}

func NewOkxSwapPoller(api *swap.API, repo *database.OkxSwapSymbolRepo, nc *nats.Conn, pollInterval time.Duration) *OkxSwapPoller {
	return &OkxSwapPoller{
		api:          api,
		repo:         repo,
		nc:           nc,
		pollInterval: pollInterval,
	}
}

func (p *OkxSwapPoller) Run(ctx context.Context, ready *sync.WaitGroup) {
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

func (p *OkxSwapPoller) poll(ctx context.Context) {
	slog.Info("okx swap: polling symbols")

	info, err := p.api.FetchInstruments(ctx)
	if err != nil {
		slog.Error("okx swap: fetch instruments", "error", err)
		return
	}

	var filtered []swap.SymbolInfo
	for _, s := range info.Symbols {
		if s.CtType == "linear" && s.SettleCcy == "USDT" {
			filtered = append(filtered, s)
		}
	}

	existing, err := p.repo.GetAll(ctx)
	if err != nil {
		slog.Error("okx swap: get all symbols", "error", err)
		return
	}

	firstRun := len(existing) == 0

	existingMap := make(map[string]database.OkxSwapSymbol, len(existing))
	for _, s := range existing {
		existingMap[s.Symbol] = s
	}

	var toUpsert []database.OkxSwapSymbol
	var events []SymbolEvent

	for _, s := range filtered {
		baseAsset := parseOkxSwapBaseAsset(s.InstFamily)
		dbSymbol := database.OkxSwapSymbol{
			Symbol:     s.InstID,
			Status:     s.State,
			BaseAsset:  baseAsset,
			TickSize:   s.TickSz,
			Multiplier: s.CtVal,
		}
		toUpsert = append(toUpsert, dbSymbol)

		if !firstRun {
			prev, exists := existingMap[s.InstID]
			if !exists {
				events = append(events, SymbolEvent{
					Exchange:   "okx",
					MarketType: "swap",
					Symbol:     s.InstID,
					BaseAsset:  baseAsset,
					Status:     s.State,
					TickSize:   s.TickSz,
					EventType:  EventListed,
					Multiplier: s.CtVal,
				})
			} else if prev.TickSize != s.TickSz {
				events = append(events, SymbolEvent{
					Exchange:   "okx",
					MarketType: "swap",
					Symbol:     s.InstID,
					BaseAsset:  baseAsset,
					Status:     s.State,
					TickSize:   s.TickSz,
					EventType:  EventTickSizeChanged,
					Multiplier: s.CtVal,
				})
			} else if prev.Status != s.State {
				events = append(events, SymbolEvent{
					Exchange:   "okx",
					MarketType: "swap",
					Symbol:     s.InstID,
					BaseAsset:  baseAsset,
					Status:     s.State,
					TickSize:   s.TickSz,
					EventType:  EventStatusChanged,
					Multiplier: s.CtVal,
				})
			} else if prev.Multiplier != s.CtVal {
				events = append(events, SymbolEvent{
					Exchange:   "okx",
					MarketType: "swap",
					Symbol:     s.InstID,
					BaseAsset:  baseAsset,
					Status:     s.State,
					TickSize:   s.TickSz,
					EventType:  EventMultiplierChanged,
					Multiplier: s.CtVal,
				})
			}
		}

		delete(existingMap, s.InstID)
	}

	if !firstRun {
		for _, s := range existingMap {
			if s.Status != "Closed" {
				toUpsert = append(toUpsert, database.OkxSwapSymbol{
					Symbol:     s.Symbol,
					Status:     "Closed",
					BaseAsset:  s.BaseAsset,
					TickSize:   s.TickSize,
					Multiplier: s.Multiplier,
				})
				events = append(events, SymbolEvent{
					Exchange:   "okx",
					MarketType: "swap",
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
			slog.Error("okx swap: upsert symbols", "error", err)
			return
		}
	}

	for _, e := range events {
		p.publish(ctx, e)
	}

	slog.Info("okx swap: poll complete", "total", len(toUpsert), "events", len(events))
}

func (p *OkxSwapPoller) publish(ctx context.Context, event SymbolEvent) {
	data, err := json.Marshal(event)
	if err != nil {
		slog.Error("okx swap: marshal event", "error", err)
		return
	}

	subject := "symbol.updated.okx.swap"
	backoff := time.Second
	for {
		if err := p.nc.Publish(subject, data); err == nil {
			return
		} else {
			slog.Warn("okx swap: publish failed, retrying", "symbol", event.Symbol, "error", err, "backoff", backoff)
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

func parseOkxSwapBaseAsset(instFamily string) string {
	if idx := strings.Index(instFamily, "-"); idx >= 0 {
		return instFamily[:idx]
	}
	return instFamily
}
