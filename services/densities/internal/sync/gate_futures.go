package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"sync"

	"github.com/nats-io/nats.go"
	"warden/services/densities/internal/database"
)

type GateFuturesChange struct {
	Symbol           string
	Active           bool
	QuantoMultiplier float64
}

type gateFuturesSymbolResponse struct {
	Symbol           string `json:"symbol"`
	BaseAsset        string `json:"base_asset"`
	Status           string `json:"status"`
	TickSize         string `json:"tick_size"`
	QuantoMultiplier string `json:"quanto_multiplier"`
}

type gateFuturesSymbolEvent struct {
	Symbol           string `json:"symbol"`
	BaseAsset        string `json:"base_asset"`
	Status           string `json:"status"`
	TickSize         string `json:"tick_size"`
	QuantoMultiplier string `json:"quanto_multiplier"`
}

type GateFuturesSync struct {
	symbolsAPIURL string
	repo          *database.GateFuturesSymbolRepo
	httpClient    *http.Client

	subMu                sync.RWMutex
	subscribers          []chan<- SymbolChange
	orderbookSubscribers []chan<- GateFuturesChange
}

func NewGateFuturesSync(symbolsAPIURL string, repo *database.GateFuturesSymbolRepo) *GateFuturesSync {
	return &GateFuturesSync{
		symbolsAPIURL: symbolsAPIURL,
		repo:          repo,
		httpClient:    &http.Client{},
	}
}

func (s *GateFuturesSync) OnChange() <-chan SymbolChange {
	ch := make(chan SymbolChange, 64)
	s.subMu.Lock()
	s.subscribers = append(s.subscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *GateFuturesSync) OnOrderbookChange() <-chan GateFuturesChange {
	ch := make(chan GateFuturesChange, 64)
	s.subMu.Lock()
	s.orderbookSubscribers = append(s.orderbookSubscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *GateFuturesSync) InitialLoad(ctx context.Context) {
	url := fmt.Sprintf("%s/api/v1/symbols/gate/futures", s.symbolsAPIURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		slog.Error("gate futures initial load: create request failed", "error", err)
		return
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		slog.Error("gate futures initial load: fetch failed", "error", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Error("gate futures initial load: unexpected status", "status", resp.StatusCode)
		return
	}

	var symbols []gateFuturesSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		slog.Error("gate futures initial load: decode failed", "error", err)
		return
	}

	rows := make([]database.GateFuturesSymbol, len(symbols))
	for i, sym := range symbols {
		rows[i] = database.GateFuturesSymbol{
			Symbol:           sym.Symbol,
			BaseAsset:        sym.BaseAsset,
			Status:           sym.Status,
			TickSize:         sym.TickSize,
			QuantoMultiplier: sym.QuantoMultiplier,
		}
	}

	if err := s.repo.DeleteAll(ctx); err != nil {
		slog.Error("gate futures initial load: delete failed", "error", err)
		return
	}

	if err := s.repo.Upsert(ctx, rows); err != nil {
		slog.Error("gate futures initial load: upsert failed", "error", err)
		return
	}

	slog.Info("gate futures initial load complete", "count", len(rows))
}

func (s *GateFuturesSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	return nc.Subscribe("symbol.updated.gate.futures", func(msg *nats.Msg) {
		var event gateFuturesSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("gate futures symbol event: unmarshal failed", "error", err)
			return
		}

		err := s.repo.Upsert(context.Background(), []database.GateFuturesSymbol{
			{
				Symbol:           event.Symbol,
				BaseAsset:        event.BaseAsset,
				Status:           event.Status,
				TickSize:         event.TickSize,
				QuantoMultiplier: event.QuantoMultiplier,
			},
		})
		if err != nil {
			slog.Error("gate futures symbol event: upsert failed", "symbol", event.Symbol, "error", err)
			return
		}

		active := event.Status == "trading"
		s.notify(SymbolChange{
			Symbol:    event.Symbol,
			BaseAsset: event.BaseAsset,
			Active:    active,
		})

		var mult float64
		if event.QuantoMultiplier != "" {
			mult, _ = strconv.ParseFloat(event.QuantoMultiplier, 64)
		}
		s.notifyOrderbook(GateFuturesChange{
			Symbol:           event.Symbol,
			Active:           active,
			QuantoMultiplier: mult,
		})

		slog.Debug("gate futures symbol updated", "symbol", event.Symbol, "status", event.Status)
	})
}

func (s *GateFuturesSync) notify(change SymbolChange) {
	s.subMu.RLock()
	subs := s.subscribers
	s.subMu.RUnlock()
	for _, ch := range subs {
		select {
		case ch <- change:
		default:
			slog.Warn("symbol change channel full, dropping", "symbol", change.Symbol)
		}
	}
}

func (s *GateFuturesSync) notifyOrderbook(change GateFuturesChange) {
	s.subMu.RLock()
	subs := s.orderbookSubscribers
	s.subMu.RUnlock()
	for _, ch := range subs {
		select {
		case ch <- change:
		default:
			slog.Warn("orderbook change channel full, dropping", "symbol", change.Symbol)
		}
	}
}
