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

type gateSymbolResponse struct {
	Symbol     string `json:"symbol"`
	Status     string `json:"status"`
	BaseAsset  string `json:"base_asset"`
	Multiplier string `json:"quanto_multiplier"`
}

type gateSymbolEvent struct {
	Symbol     string `json:"symbol"`
	Status     string `json:"status"`
	BaseAsset  string `json:"base_asset"`
	Multiplier string `json:"quanto_multiplier"`
}

type GateSync struct {
	symbolsAPIURL string
	marketType    string
	store         *Store
	httpClient    *http.Client

	subMu       sync.RWMutex
	subscribers []chan<- SymbolChange
}

func NewGateSync(symbolsAPIURL, marketType string, store *Store) *GateSync {
	return &GateSync{
		symbolsAPIURL: symbolsAPIURL,
		marketType:    marketType,
		store:         store,
		httpClient:    &http.Client{},
	}
}

func (s *GateSync) OnChange() <-chan SymbolChange {
	ch := make(chan SymbolChange, 64)
	s.subMu.Lock()
	s.subscribers = append(s.subscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *GateSync) InitialLoad(ctx context.Context) error {
	url := fmt.Sprintf("%s/api/v1/symbols/gate/%s", s.symbolsAPIURL, s.marketType)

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

	var symbols []gateSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		return fmt.Errorf("decode symbols: %w", err)
	}

	rows := make([]Symbol, 0, len(symbols))
	for _, sym := range symbols {
		mul := 1.0
		if s.marketType != "spot" {
			var err error
			mul, err = strconv.ParseFloat(sym.Multiplier, 64)
			if err != nil || mul <= 0 {
				slog.Warn("gate initial load: invalid multiplier, skipping", "symbol", sym.Symbol, "multiplier", sym.Multiplier)
				continue
			}
		}
		rows = append(rows, Symbol{
			Symbol:     sym.Symbol,
			BaseAsset:  sym.BaseAsset,
			Status:     sym.Status,
			Multiplier: mul,
		})
	}
	s.store.Set(rows)

	slog.Info("gate initial load complete", "market", s.marketType, "count", len(rows))
	return nil
}

func (s *GateSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	subject := fmt.Sprintf("symbol.updated.gate.%s", s.marketType)
	return nc.Subscribe(subject, func(msg *nats.Msg) {
		var event gateSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("gate symbol event: unmarshal failed", "error", err)
			return
		}

		mul := 1.0
		if s.marketType != "spot" {
			var err error
			mul, err = strconv.ParseFloat(event.Multiplier, 64)
			if err != nil || mul <= 0 {
				slog.Warn("gate symbol event: invalid multiplier", "symbol", event.Symbol, "multiplier", event.Multiplier)
				return
			}
		}

		s.store.Update(Symbol{
			Symbol:     event.Symbol,
			BaseAsset:  event.BaseAsset,
			Status:     event.Status,
			Multiplier: mul,
		})

		change := SymbolChange{
			Symbol: event.Symbol,
			Active: (event.Status == "trading" || event.Status == "tradable"),
		}
		s.notify(change)

		slog.Info("gate symbol updated", "symbol", event.Symbol, "status", event.Status)
	})
}

func (s *GateSync) notify(change SymbolChange) {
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
