package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync"

	"github.com/nats-io/nats.go"
	"warden/services/densities/internal/database"
)

type bybitSymbolResponse struct {
	Symbol    string `json:"symbol"`
	BaseAsset string `json:"base_asset"`
	Status    string `json:"status"`
	TickSize  string `json:"tick_size"`
}

type bybitSymbolEvent struct {
	Symbol     string `json:"symbol"`
	BaseAsset  string `json:"base_asset"`
	Status     string `json:"status"`
	TickSize   string `json:"tick_size"`
	HasFutures bool   `json:"has_futures"`
}

type BybitSync struct {
	symbolsAPIURL string
	marketType    string
	futuresOnly   bool
	repo          *database.BybitSymbolRepo
	httpClient    *http.Client

	subMu       sync.RWMutex
	subscribers []chan<- SymbolChange
}

func NewBybitSync(symbolsAPIURL, marketType string, futuresOnly bool, repo *database.BybitSymbolRepo) *BybitSync {
	return &BybitSync{
		symbolsAPIURL: symbolsAPIURL,
		marketType:    marketType,
		futuresOnly:   futuresOnly,
		repo:          repo,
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

func (s *BybitSync) InitialLoad(ctx context.Context) {
	url := fmt.Sprintf("%s/api/v1/symbols/bybit/%s", s.symbolsAPIURL, s.marketType)
	if s.futuresOnly {
		url += "?has_futures=true"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		slog.Error("bybit initial load: create request failed", "error", err)
		return
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		slog.Error("bybit initial load: fetch failed", "error", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Error("bybit initial load: unexpected status", "status", resp.StatusCode)
		return
	}

	var symbols []bybitSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		slog.Error("bybit initial load: decode failed", "error", err)
		return
	}

	if err := s.repo.DeleteAll(ctx); err != nil {
		slog.Error("bybit initial load: delete failed", "error", err)
		return
	}

	rows := make([]database.BybitSymbol, len(symbols))
	for i, sym := range symbols {
		rows[i] = database.BybitSymbol{
			Symbol:    sym.Symbol,
			BaseAsset: sym.BaseAsset,
			Status:    sym.Status,
			TickSize:  sym.TickSize,
		}
	}

	if err := s.repo.Upsert(ctx, rows); err != nil {
		slog.Error("bybit initial load: upsert failed", "error", err)
		return
	}

	slog.Info("bybit initial load complete", "market", s.marketType, "count", len(rows))
}

func (s *BybitSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	subject := fmt.Sprintf("symbol.updated.bybit.%s", s.marketType)
	return nc.Subscribe(subject, func(msg *nats.Msg) {
		var event bybitSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("bybit symbol event: unmarshal failed", "error", err)
			return
		}

		err := s.repo.Upsert(context.Background(), []database.BybitSymbol{
			{Symbol: event.Symbol, BaseAsset: event.BaseAsset, Status: event.Status, TickSize: event.TickSize},
		})
		if err != nil {
			slog.Error("bybit symbol event: upsert failed", "symbol", event.Symbol, "error", err)
			return
		}

		active := event.Status == "Trading"
		if s.futuresOnly && !event.HasFutures {
			active = false
		}
		change := SymbolChange{
			Symbol:    event.Symbol,
			BaseAsset: event.BaseAsset,
			Active:    active,
		}
		s.notify(change)

		slog.Debug("bybit symbol updated", "symbol", event.Symbol, "status", event.Status)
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
