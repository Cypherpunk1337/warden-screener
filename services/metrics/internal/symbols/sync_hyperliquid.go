package symbols

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"

	"github.com/nats-io/nats.go"
)

type hyperliquidSymbolResponse struct {
	Symbol    string `json:"symbol"`
	Status    string `json:"status"`
	BaseAsset string `json:"base_asset"`
}

type hyperliquidSymbolEvent struct {
	Symbol    string `json:"symbol"`
	Status    string `json:"status"`
	BaseAsset string `json:"base_asset"`
}

type HyperliquidSync struct {
	symbolsAPIURL string
	marketType    string
	store         *Store
	httpClient    *http.Client

	subMu       sync.RWMutex
	subscribers []chan<- SymbolChange
}

func NewHyperliquidSync(symbolsAPIURL, marketType string, store *Store) *HyperliquidSync {
	return &HyperliquidSync{
		symbolsAPIURL: symbolsAPIURL,
		marketType:    marketType,
		store:         store,
		httpClient:    &http.Client{},
	}
}

func (s *HyperliquidSync) OnChange() <-chan SymbolChange {
	ch := make(chan SymbolChange, 64)
	s.subMu.Lock()
	s.subscribers = append(s.subscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *HyperliquidSync) InitialLoad(ctx context.Context) error {
	url := fmt.Sprintf("%s/api/v1/symbols/hyperliquid/%s", s.symbolsAPIURL, s.marketType)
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

	var symbols []hyperliquidSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		return fmt.Errorf("decode symbols: %w", err)
	}

	rows := make([]Symbol, len(symbols))
	for i, sym := range symbols {
		rows[i] = Symbol{
			Symbol:    sym.Symbol,
			BaseAsset: sym.BaseAsset,
			Status:    sym.Status,
		}
	}
	s.store.Set(rows)

	slog.Info("hyperliquid initial load complete", "market", s.marketType, "count", len(rows))
	return nil
}

func (s *HyperliquidSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	subject := fmt.Sprintf("symbol.updated.hyperliquid.%s", s.marketType)
	return nc.Subscribe(subject, func(msg *nats.Msg) {
		var event hyperliquidSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("hyperliquid symbol event: unmarshal failed", "error", err)
			return
		}
		status := event.Status

		s.store.Update(Symbol{
			Symbol:    event.Symbol,
			BaseAsset: event.BaseAsset,
			Status:    status,
		})

		change := SymbolChange{
			Symbol: event.Symbol,
			Active: status == "TRADING",
		}
		s.notify(change)

		slog.Info("hyperliquid symbol updated", "symbol", event.Symbol, "status", event.Status)
	})
}

func (s *HyperliquidSync) notify(change SymbolChange) {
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
