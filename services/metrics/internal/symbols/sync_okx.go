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

type okxSymbolResponse struct {
	Symbol     string `json:"symbol"`
	Status     string `json:"status"`
	BaseAsset  string `json:"base_asset"`
	Multiplier string `json:"multiplier"`
}

type okxSymbolEvent struct {
	Symbol     string `json:"symbol"`
	Status     string `json:"status"`
	BaseAsset  string `json:"base_asset"`
	Multiplier string `json:"multiplier"`
}

func parseMultiplier(raw string) float64 {
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value <= 0 {
		return 0
	}
	return value
}

type OkxSync struct {
	symbolsAPIURL string
	marketType    string
	store         *Store
	httpClient    *http.Client

	subMu       sync.RWMutex
	subscribers []chan<- SymbolChange
}

func NewOkxSync(symbolsAPIURL, marketType string, store *Store) *OkxSync {
	return &OkxSync{
		symbolsAPIURL: symbolsAPIURL,
		marketType:    marketType,
		store:         store,
		httpClient:    &http.Client{},
	}
}

func (s *OkxSync) OnChange() <-chan SymbolChange {
	ch := make(chan SymbolChange, 64)
	s.subMu.Lock()
	s.subscribers = append(s.subscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *OkxSync) InitialLoad(ctx context.Context) error {
	url := fmt.Sprintf("%s/api/v1/symbols/okx/%s", s.symbolsAPIURL, s.marketType)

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

	var symbols []okxSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		return fmt.Errorf("decode symbols: %w", err)
	}

	rows := make([]Symbol, len(symbols))
	for i, sym := range symbols {
		rows[i] = Symbol{
			Symbol:     sym.Symbol,
			BaseAsset:  sym.BaseAsset,
			Status:     sym.Status,
			Multiplier: parseMultiplier(sym.Multiplier),
		}
	}
	s.store.Set(rows)

	slog.Info("okx initial load complete", "market", s.marketType, "count", len(rows))
	return nil
}

func (s *OkxSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	subject := fmt.Sprintf("symbol.updated.okx.%s", s.marketType)
	return nc.Subscribe(subject, func(msg *nats.Msg) {
		var event okxSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("okx symbol event: unmarshal failed", "error", err)
			return
		}

		s.store.Update(Symbol{
			Symbol:     event.Symbol,
			BaseAsset:  event.BaseAsset,
			Status:     event.Status,
			Multiplier: parseMultiplier(event.Multiplier),
		})

		change := SymbolChange{
			Symbol: event.Symbol,
			Active: event.Status == "live",
		}
		s.notify(change)

		slog.Info("okx symbol updated", "symbol", event.Symbol, "status", event.Status)
	})
}

func (s *OkxSync) notify(change SymbolChange) {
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
