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

type bitgetSymbolResponse struct {
	Symbol    string `json:"symbol"`
	Status    string `json:"status"`
	BaseAsset string `json:"base_asset"`
}

type bitgetSymbolEvent struct {
	Symbol     string `json:"symbol"`
	Status     string `json:"status"`
	BaseAsset  string `json:"base_asset"`
	HasFutures bool   `json:"has_futures"`
}

type BitgetSync struct {
	symbolsAPIURL string
	marketType    string
	store         *Store
	httpClient    *http.Client

	subMu       sync.RWMutex
	subscribers []chan<- SymbolChange
}

func NewBitgetSync(symbolsAPIURL, marketType string, store *Store) *BitgetSync {
	return &BitgetSync{
		symbolsAPIURL: symbolsAPIURL,
		marketType:    marketType,
		store:         store,
		httpClient:    &http.Client{},
	}
}

func (s *BitgetSync) OnChange() <-chan SymbolChange {
	ch := make(chan SymbolChange, 64)
	s.subMu.Lock()
	s.subscribers = append(s.subscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *BitgetSync) InitialLoad(ctx context.Context) error {
	url := fmt.Sprintf("%s/api/v1/symbols/bitget/%s", s.symbolsAPIURL, s.marketType)
	if s.marketType == "spot" {
		url += "?has_futures=true"
	}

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

	var symbols []bitgetSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		return fmt.Errorf("decode symbols: %w", err)
	}

	rows := make([]Symbol, len(symbols))
	for i, sym := range symbols {
		rows[i] = Symbol{
			Symbol:    sym.Symbol,
			BaseAsset: sym.BaseAsset,
			Status:    bitgetStatus(sym.Status, true),
		}
	}
	s.store.Set(rows)

	slog.Info("bitget initial load complete", "market", s.marketType, "count", len(rows))
	return nil
}

func (s *BitgetSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	subject := fmt.Sprintf("symbol.updated.bitget.%s", s.marketType)
	return nc.Subscribe(subject, func(msg *nats.Msg) {
		var event bitgetSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("bitget symbol event: unmarshal failed", "error", err)
			return
		}
		status := bitgetStatus(event.Status, s.marketType != "spot" || event.HasFutures)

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

		slog.Info("bitget symbol updated", "symbol", event.Symbol, "status", event.Status)
	})
}

func (s *BitgetSync) notify(change SymbolChange) {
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

func bitgetStatus(status string, hasFutures bool) string {
	if hasFutures && (status == "normal" || status == "online") {
		return "TRADING"
	}
	return status
}
