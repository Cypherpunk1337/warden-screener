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

type asterSymbolResponse struct {
	Symbol    string `json:"symbol"`
	BaseAsset string `json:"base_asset"`
	Status    string `json:"status"`
	TickSize  string `json:"tick_size"`
}

type asterSymbolEvent struct {
	Symbol     string `json:"symbol"`
	BaseAsset  string `json:"base_asset"`
	Status     string `json:"status"`
	TickSize   string `json:"tick_size"`
	HasFutures bool   `json:"has_futures"`
}

type AsterSync struct {
	symbolsAPIURL string
	marketType    string
	futuresOnly   bool
	repo          *database.AsterSymbolRepo
	httpClient    *http.Client

	subMu       sync.RWMutex
	subscribers []chan<- SymbolChange
}

func NewAsterSync(symbolsAPIURL, marketType string, futuresOnly bool, repo *database.AsterSymbolRepo) *AsterSync {
	return &AsterSync{
		symbolsAPIURL: symbolsAPIURL,
		marketType:    marketType,
		futuresOnly:   futuresOnly,
		repo:          repo,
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

func (s *AsterSync) InitialLoad(ctx context.Context) {
	url := fmt.Sprintf("%s/api/v1/symbols/aster/%s", s.symbolsAPIURL, s.marketType)
	if s.futuresOnly {
		url += "?has_futures=true"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		slog.Error("aster initial load: create request failed", "error", err)
		return
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		slog.Error("aster initial load: fetch failed", "error", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Error("aster initial load: unexpected status", "status", resp.StatusCode)
		return
	}

	var symbols []asterSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		slog.Error("aster initial load: decode failed", "error", err)
		return
	}

	rows := make([]database.AsterSymbol, len(symbols))
	for i, sym := range symbols {
		rows[i] = database.AsterSymbol{
			Symbol:    sym.Symbol,
			BaseAsset: sym.BaseAsset,
			Status:    sym.Status,
			TickSize:  sym.TickSize,
		}
	}

	if err := s.repo.DeleteAll(ctx); err != nil {
		slog.Error("aster initial load: delete failed", "error", err)
		return
	}

	if err := s.repo.Upsert(ctx, rows); err != nil {
		slog.Error("aster initial load: upsert failed", "error", err)
		return
	}

	slog.Info("aster initial load complete", "market", s.marketType, "count", len(rows))
}

func (s *AsterSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	subject := fmt.Sprintf("symbol.updated.aster.%s", s.marketType)
	return nc.Subscribe(subject, func(msg *nats.Msg) {
		var event asterSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("aster symbol event: unmarshal failed", "error", err)
			return
		}

		err := s.repo.Upsert(context.Background(), []database.AsterSymbol{
			{Symbol: event.Symbol, BaseAsset: event.BaseAsset, Status: event.Status, TickSize: event.TickSize},
		})
		if err != nil {
			slog.Error("aster symbol event: upsert failed", "symbol", event.Symbol, "error", err)
			return
		}

		active := event.Status == "TRADING"
		if s.futuresOnly && !event.HasFutures {
			active = false
		}
		change := SymbolChange{
			Symbol:    event.Symbol,
			BaseAsset: event.BaseAsset,
			Active:    active,
		}
		s.notify(change)

		slog.Debug("aster symbol updated", "symbol", event.Symbol, "status", event.Status)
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
