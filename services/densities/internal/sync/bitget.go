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

type bitgetSymbolResponse struct {
	Symbol    string `json:"symbol"`
	BaseAsset string `json:"base_asset"`
	Status    string `json:"status"`
	TickSize  string `json:"tick_size"`
}

type bitgetSymbolEvent struct {
	Symbol     string `json:"symbol"`
	BaseAsset  string `json:"base_asset"`
	Status     string `json:"status"`
	TickSize   string `json:"tick_size"`
	HasFutures bool   `json:"has_futures"`
}

type BitgetSync struct {
	symbolsAPIURL string
	marketType    string
	futuresOnly   bool
	activeStatus  string
	repo          *database.BitgetSymbolRepo
	httpClient    *http.Client

	subMu       sync.RWMutex
	subscribers []chan<- SymbolChange
}

func NewBitgetSync(symbolsAPIURL, marketType string, futuresOnly bool, repo *database.BitgetSymbolRepo) *BitgetSync {
	var activeStatus string
	switch marketType {
	case "spot":
		activeStatus = "online"
	case "futures":
		activeStatus = "normal"
	}
	return &BitgetSync{
		symbolsAPIURL: symbolsAPIURL,
		marketType:    marketType,
		futuresOnly:   futuresOnly,
		activeStatus:  activeStatus,
		repo:          repo,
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

func (s *BitgetSync) InitialLoad(ctx context.Context) {
	url := fmt.Sprintf("%s/api/v1/symbols/bitget/%s", s.symbolsAPIURL, s.marketType)
	if s.futuresOnly {
		url += "?has_futures=true"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		slog.Error("bitget initial load: create request failed", "error", err)
		return
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		slog.Error("bitget initial load: fetch failed", "error", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Error("bitget initial load: unexpected status", "status", resp.StatusCode)
		return
	}

	var symbols []bitgetSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		slog.Error("bitget initial load: decode failed", "error", err)
		return
	}

	rows := make([]database.BitgetSymbol, len(symbols))
	for i, sym := range symbols {
		rows[i] = database.BitgetSymbol{
			Symbol:    sym.Symbol,
			BaseAsset: sym.BaseAsset,
			Status:    sym.Status,
			TickSize:  sym.TickSize,
		}
	}

	if err := s.repo.DeleteAll(ctx); err != nil {
		slog.Error("bitget initial load: delete failed", "error", err)
		return
	}

	if err := s.repo.Upsert(ctx, rows); err != nil {
		slog.Error("bitget initial load: upsert failed", "error", err)
		return
	}

	slog.Info("bitget initial load complete", "market", s.marketType, "count", len(rows))
}

func (s *BitgetSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	subject := fmt.Sprintf("symbol.updated.bitget.%s", s.marketType)
	return nc.Subscribe(subject, func(msg *nats.Msg) {
		var event bitgetSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("bitget symbol event: unmarshal failed", "error", err)
			return
		}

		err := s.repo.Upsert(context.Background(), []database.BitgetSymbol{
			{Symbol: event.Symbol, BaseAsset: event.BaseAsset, Status: event.Status, TickSize: event.TickSize},
		})
		if err != nil {
			slog.Error("bitget symbol event: upsert failed", "symbol", event.Symbol, "error", err)
			return
		}

		active := event.Status == s.activeStatus
		if s.futuresOnly && !event.HasFutures {
			active = false
		}
		change := SymbolChange{
			Symbol:    event.Symbol,
			BaseAsset: event.BaseAsset,
			Active:    active,
		}
		s.notify(change)

		slog.Debug("bitget symbol updated", "symbol", event.Symbol, "status", event.Status)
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
