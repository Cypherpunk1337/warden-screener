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

const OkxLiveStatus = "live"

type okxSymbolResponse struct {
	Symbol     string `json:"symbol"`
	Status     string `json:"status"`
	BaseAsset  string `json:"base_asset"`
	TickSize   string `json:"tick_size"`
	Multiplier string `json:"multiplier"`
}

type okxSymbolEvent struct {
	Symbol     string `json:"symbol"`
	Status     string `json:"status"`
	BaseAsset  string `json:"base_asset"`
	TickSize   string `json:"tick_size"`
	Multiplier string `json:"multiplier"`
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

	rows := make([]Symbol, 0, len(symbols))
	for _, sym := range symbols {
		tick, err := strconv.ParseFloat(sym.TickSize, 64)
		if err != nil || tick <= 0 {
			slog.Warn("okx initial load: invalid tick_size, skipping", "symbol", sym.Symbol, "tick_size", sym.TickSize)
			continue
		}
		mul, err := strconv.ParseFloat(sym.Multiplier, 64)
		if err != nil || mul <= 0 {
			slog.Warn("okx initial load: invalid multiplier, skipping", "symbol", sym.Symbol, "multiplier", sym.Multiplier)
			continue
		}
		rows = append(rows, Symbol{
			Symbol:     sym.Symbol,
			BaseAsset:  sym.BaseAsset,
			Status:     sym.Status,
			TickSize:   tick,
			Multiplier: mul,
		})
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

		tick, err := strconv.ParseFloat(event.TickSize, 64)
		if err != nil || tick <= 0 {
			slog.Warn("okx symbol event: invalid tick_size", "symbol", event.Symbol, "tick_size", event.TickSize)
			return
		}
		mul, err := strconv.ParseFloat(event.Multiplier, 64)
		if err != nil || mul <= 0 {
			slog.Warn("okx symbol event: invalid multiplier", "symbol", event.Symbol, "multiplier", event.Multiplier)
			return
		}

		s.store.Update(Symbol{
			Symbol:     event.Symbol,
			BaseAsset:  event.BaseAsset,
			Status:     event.Status,
			TickSize:   tick,
			Multiplier: mul,
		})

		change := SymbolChange{
			Symbol: event.Symbol,
			Active: event.Status == OkxLiveStatus,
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
