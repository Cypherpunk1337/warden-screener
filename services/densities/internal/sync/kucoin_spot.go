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

type kucoinSpotSymbolResponse struct {
	Symbol    string `json:"symbol"`
	BaseAsset string `json:"base_asset"`
	Status    string `json:"status"`
	TickSize  string `json:"tick_size"`
}

type kucoinSpotSymbolEvent struct {
	Symbol     string `json:"symbol"`
	BaseAsset  string `json:"base_asset"`
	Status     string `json:"status"`
	TickSize   string `json:"tick_size"`
	HasFutures bool   `json:"has_futures"`
}

type KucoinSpotSync struct {
	symbolsAPIURL string
	futuresOnly   bool
	repo          *database.KucoinSpotSymbolRepo
	httpClient    *http.Client

	subMu       sync.RWMutex
	subscribers []chan<- SymbolChange
}

func NewKucoinSpotSync(symbolsAPIURL string, futuresOnly bool, repo *database.KucoinSpotSymbolRepo) *KucoinSpotSync {
	return &KucoinSpotSync{
		symbolsAPIURL: symbolsAPIURL,
		futuresOnly:   futuresOnly,
		repo:          repo,
		httpClient:    &http.Client{},
	}
}

func (s *KucoinSpotSync) OnChange() <-chan SymbolChange {
	ch := make(chan SymbolChange, 64)
	s.subMu.Lock()
	s.subscribers = append(s.subscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *KucoinSpotSync) InitialLoad(ctx context.Context) {
	url := fmt.Sprintf("%s/api/v1/symbols/kucoin/spot", s.symbolsAPIURL)
	if s.futuresOnly {
		url += "?has_futures=true"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		slog.Error("kucoin spot initial load: create request failed", "error", err)
		return
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		slog.Error("kucoin spot initial load: fetch failed", "error", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Error("kucoin spot initial load: unexpected status", "status", resp.StatusCode)
		return
	}

	var symbols []kucoinSpotSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		slog.Error("kucoin spot initial load: decode failed", "error", err)
		return
	}

	rows := make([]database.KucoinSpotSymbol, len(symbols))
	for i, sym := range symbols {
		rows[i] = database.KucoinSpotSymbol{
			Symbol:    sym.Symbol,
			BaseAsset: sym.BaseAsset,
			Status:    sym.Status,
			TickSize:  sym.TickSize,
		}
	}

	if err := s.repo.DeleteAll(ctx); err != nil {
		slog.Error("kucoin spot initial load: delete failed", "error", err)
		return
	}

	if err := s.repo.Upsert(ctx, rows); err != nil {
		slog.Error("kucoin spot initial load: upsert failed", "error", err)
		return
	}

	slog.Info("kucoin spot initial load complete", "count", len(rows))
}

func (s *KucoinSpotSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	return nc.Subscribe("symbol.updated.kucoin.spot", func(msg *nats.Msg) {
		var event kucoinSpotSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("kucoin spot symbol event: unmarshal failed", "error", err)
			return
		}

		err := s.repo.Upsert(context.Background(), []database.KucoinSpotSymbol{
			{Symbol: event.Symbol, BaseAsset: event.BaseAsset, Status: event.Status, TickSize: event.TickSize},
		})
		if err != nil {
			slog.Error("kucoin spot symbol event: upsert failed", "symbol", event.Symbol, "error", err)
			return
		}

		active := event.Status == "trading"
		if s.futuresOnly && !event.HasFutures {
			active = false
		}
		change := SymbolChange{
			Symbol:    event.Symbol,
			BaseAsset: event.BaseAsset,
			Active:    active,
		}
		s.notify(change)

		slog.Debug("kucoin spot symbol updated", "symbol", event.Symbol, "status", event.Status)
	})
}

func (s *KucoinSpotSync) notify(change SymbolChange) {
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
