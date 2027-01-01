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

type asterSymbolResponse struct {
	Symbol    string `json:"symbol"`
	Status    string `json:"status"`
	BaseAsset string `json:"base_asset"`
}

type asterSymbolEvent struct {
	Symbol    string `json:"symbol"`
	Status    string `json:"status"`
	BaseAsset string `json:"base_asset"`
}

type AsterSync struct {
	symbolsAPIURL string
	marketType    string
	store         *Store
	httpClient    *http.Client

	subMu       sync.RWMutex
	subscribers []chan<- SymbolChange
}

func NewAsterSync(symbolsAPIURL, marketType string, store *Store) *AsterSync {
	return &AsterSync{
		symbolsAPIURL: symbolsAPIURL,
		marketType:    marketType,
		store:         store,
		httpClient:    &http.Client{},
	}
}

func (s *AsterSync) OnChange() <-chan SymbolChange {
	ch := make(chan SymbolChange, 64)
	s.subMu.Lock()
	s.subscribers = append(s.subscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *AsterSync) InitialLoad(ctx context.Context) error {
	url := fmt.Sprintf("%s/api/v1/symbols/aster/%s", s.symbolsAPIURL, s.marketType)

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

	var symbols []asterSymbolResponse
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

	slog.Info("aster initial load complete", "market", s.marketType, "count", len(rows))
	return nil
}

func (s *AsterSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	subject := fmt.Sprintf("symbol.updated.aster.%s", s.marketType)
	return nc.Subscribe(subject, func(msg *nats.Msg) {
		var event asterSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("aster symbol event: unmarshal failed", "error", err)
			return
		}

		s.store.Update(Symbol{
			Symbol:    event.Symbol,
			BaseAsset: event.BaseAsset,
			Status:    event.Status,
		})

		change := SymbolChange{
			Symbol: event.Symbol,
			Active: event.Status == "TRADING",
		}
		s.notify(change)

		slog.Info("aster symbol updated", "symbol", event.Symbol, "status", event.Status)
	})
}

func (s *AsterSync) notify(change SymbolChange) {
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
