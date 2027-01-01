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

type gateSpotSymbolResponse struct {
	Symbol    string `json:"symbol"`
	BaseAsset string `json:"base_asset"`
	Status    string `json:"status"`
	TickSize  string `json:"tick_size"`
}

type gateSpotSymbolEvent struct {
	Symbol     string `json:"symbol"`
	BaseAsset  string `json:"base_asset"`
	Status     string `json:"status"`
	TickSize   string `json:"tick_size"`
	HasFutures bool   `json:"has_futures"`
}

type GateSpotSync struct {
	symbolsAPIURL string
	futuresOnly   bool
	repo          *database.GateSpotSymbolRepo
	httpClient    *http.Client

	subMu       sync.RWMutex
	subscribers []chan<- SymbolChange
}

func NewGateSpotSync(symbolsAPIURL string, futuresOnly bool, repo *database.GateSpotSymbolRepo) *GateSpotSync {
	return &GateSpotSync{
		symbolsAPIURL: symbolsAPIURL,
		futuresOnly:   futuresOnly,
		repo:          repo,
		httpClient:    &http.Client{},
	}
}

func (s *GateSpotSync) OnChange() <-chan SymbolChange {
	ch := make(chan SymbolChange, 64)
	s.subMu.Lock()
	s.subscribers = append(s.subscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *GateSpotSync) InitialLoad(ctx context.Context) {
	url := fmt.Sprintf("%s/api/v1/symbols/gate/spot", s.symbolsAPIURL)
	if s.futuresOnly {
		url += "?has_futures=true"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		slog.Error("gate spot initial load: create request failed", "error", err)
		return
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		slog.Error("gate spot initial load: fetch failed", "error", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Error("gate spot initial load: unexpected status", "status", resp.StatusCode)
		return
	}

	var symbols []gateSpotSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		slog.Error("gate spot initial load: decode failed", "error", err)
		return
	}

	rows := make([]database.GateSpotSymbol, len(symbols))
	for i, sym := range symbols {
		rows[i] = database.GateSpotSymbol{
			Symbol:    sym.Symbol,
			BaseAsset: sym.BaseAsset,
			Status:    sym.Status,
			TickSize:  sym.TickSize,
		}
	}

	if err := s.repo.DeleteAll(ctx); err != nil {
		slog.Error("gate spot initial load: delete failed", "error", err)
		return
	}

	if err := s.repo.Upsert(ctx, rows); err != nil {
		slog.Error("gate spot initial load: upsert failed", "error", err)
		return
	}

	slog.Info("gate spot initial load complete", "count", len(rows))
}

func (s *GateSpotSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	return nc.Subscribe("symbol.updated.gate.spot", func(msg *nats.Msg) {
		var event gateSpotSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("gate spot symbol event: unmarshal failed", "error", err)
			return
		}

		err := s.repo.Upsert(context.Background(), []database.GateSpotSymbol{
			{Symbol: event.Symbol, BaseAsset: event.BaseAsset, Status: event.Status, TickSize: event.TickSize},
		})
		if err != nil {
			slog.Error("gate spot symbol event: upsert failed", "symbol", event.Symbol, "error", err)
			return
		}

		active := event.Status == "tradable"
		if s.futuresOnly && !event.HasFutures {
			active = false
		}
		change := SymbolChange{
			Symbol:    event.Symbol,
			BaseAsset: event.BaseAsset,
			Active:    active,
		}
		s.notify(change)

		slog.Debug("gate spot symbol updated", "symbol", event.Symbol, "status", event.Status)
	})
}

func (s *GateSpotSync) notify(change SymbolChange) {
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
