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

type kucoinSymbolResponse struct {
	Multiplier string `json:"multiplier"`
	Symbol     string `json:"symbol"`
	Status     string `json:"status"`
	BaseAsset  string `json:"base_asset"`
}

type kucoinSymbolEvent struct {
	Multiplier string `json:"multiplier"`
	Symbol     string `json:"symbol"`
	Status     string `json:"status"`
	BaseAsset  string `json:"base_asset"`
	HasFutures bool   `json:"has_futures"`
}

type KucoinSync struct {
	symbolsAPIURL string
	marketType    string
	store         *Store
	httpClient    *http.Client

	subMu       sync.RWMutex
	subscribers []chan<- SymbolChange
}

func NewKucoinSync(symbolsAPIURL, marketType string, store *Store) *KucoinSync {
	return &KucoinSync{
		symbolsAPIURL: symbolsAPIURL,
		marketType:    marketType,
		store:         store,
		httpClient:    &http.Client{},
	}
}

func (s *KucoinSync) OnChange() <-chan SymbolChange {
	ch := make(chan SymbolChange, 64)
	s.subMu.Lock()
	s.subscribers = append(s.subscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *KucoinSync) InitialLoad(ctx context.Context) error {
	url := fmt.Sprintf("%s/api/v1/symbols/kucoin/%s", s.symbolsAPIURL, s.marketType)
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

	var symbols []kucoinSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		return fmt.Errorf("decode symbols: %w", err)
	}

	rows := make([]Symbol, len(symbols))
	for i, sym := range symbols {
		rows[i] = Symbol{
			Symbol:     sym.Symbol,
			BaseAsset:  kucoinBaseAsset(sym.BaseAsset),
			Status:     kucoinStatus(sym.Status, true),
			Multiplier: kucoinMultiplier(sym.Multiplier),
		}
	}
	s.store.Set(rows)

	slog.Info("kucoin initial load complete", "market", s.marketType, "count", len(rows))
	return nil
}

func (s *KucoinSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	subject := fmt.Sprintf("symbol.updated.kucoin.%s", s.marketType)
	return nc.Subscribe(subject, func(msg *nats.Msg) {
		var event kucoinSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("kucoin symbol event: unmarshal failed", "error", err)
			return
		}
		status := kucoinStatus(event.Status, s.marketType != "spot" || event.HasFutures)

		s.store.Update(Symbol{
			Symbol:     event.Symbol,
			BaseAsset:  kucoinBaseAsset(event.BaseAsset),
			Status:     status,
			Multiplier: kucoinMultiplier(event.Multiplier),
		})

		change := SymbolChange{
			Symbol: event.Symbol,
			Active: status == "TRADING",
		}
		s.notify(change)

		slog.Info("kucoin symbol updated", "symbol", event.Symbol, "status", event.Status)
	})
}

func (s *KucoinSync) notify(change SymbolChange) {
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

func kucoinStatus(status string, hasFutures bool) string {
	if hasFutures && (status == "trading" || status == "Open") {
		return "TRADING"
	}
	return status
}

func kucoinBaseAsset(baseAsset string) string {
	if baseAsset == "XBT" {
		return "BTC"
	}
	return baseAsset
}

func kucoinMultiplier(raw string) float64 {
	multiplier, err := strconv.ParseFloat(raw, 64)
	if err != nil || multiplier <= 0 {
		return 1
	}
	return multiplier
}
