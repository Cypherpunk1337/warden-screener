package symbols

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync"

	"github.com/nats-io/nats.go"
)

const BybitTradingStatus = "Trading"

type bybitSymbolResponse struct {
	Symbol    string `json:"symbol"`
	Status    string `json:"status"`
	BaseAsset string `json:"base_asset"`
	TickSize  string `json:"tick_size"`
}

type bybitSymbolEvent struct {
	Symbol    string `json:"symbol"`
	Status    string `json:"status"`
	BaseAsset string `json:"base_asset"`
	TickSize  string `json:"tick_size"`
}

type BybitSync struct {
	symbolsAPIURL string
	marketType    string
	store         *Store
	httpClient    *http.Client

	subMu       sync.RWMutex
	subscribers []chan<- SymbolChange
}

func NewBybitSync(symbolsAPIURL, marketType string, store *Store) *BybitSync {
	return &BybitSync{
		symbolsAPIURL: symbolsAPIURL,
		marketType:    marketType,
		store:         store,
		httpClient:    &http.Client{},
	}
}

func (s *BybitSync) OnChange() <-chan SymbolChange {
	ch := make(chan SymbolChange, 64)
	s.subMu.Lock()
	s.subscribers = append(s.subscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *BybitSync) InitialLoad(ctx context.Context) error {
	url := fmt.Sprintf("%s/api/v1/symbols/bybit/%s", s.symbolsAPIURL, s.marketType)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("fetch symbols: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	var symbols []bybitSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		return fmt.Errorf("decode symbols: %w", err)
	}

	rows := make([]Symbol, 0, len(symbols))
	for _, sym := range symbols {
		tick, err := strconv.ParseFloat(sym.TickSize, 64)
		if err != nil || tick <= 0 {
			slog.Warn("bybit initial load: invalid tick_size, skipping", "symbol", sym.Symbol, "tick_size", sym.TickSize)
			continue
		}
		rows = append(rows, Symbol{
			Symbol:     sym.Symbol,
			BaseAsset:  sym.BaseAsset,
			Status:     sym.Status,
			TickSize:   tick,
			Multiplier: 1,
		})
	}
	s.store.Set(rows)

	slog.Info("bybit initial load complete", "market", s.marketType, "count", len(rows))
	return nil
}

func (s *BybitSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	subject := fmt.Sprintf("symbol.updated.bybit.%s", s.marketType)
	return nc.Subscribe(subject, func(msg *nats.Msg) {
		var event bybitSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("bybit symbol event: unmarshal failed", "error", err)
			return
		}

		tick, err := strconv.ParseFloat(event.TickSize, 64)
		if err != nil || tick <= 0 {
			slog.Warn("bybit symbol event: invalid tick_size", "symbol", event.Symbol, "tick_size", event.TickSize)
			return
		}

		s.store.Update(Symbol{
			Symbol:     event.Symbol,
			BaseAsset:  event.BaseAsset,
			Status:     event.Status,
			TickSize:   tick,
			Multiplier: 1,
		})

		change := SymbolChange{
			Symbol: event.Symbol,
			Active: event.Status == BybitTradingStatus,
		}
		s.notify(change)

		slog.Info("bybit symbol updated", "symbol", event.Symbol, "status", event.Status)
	})
}

func (s *BybitSync) notify(change SymbolChange) {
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
