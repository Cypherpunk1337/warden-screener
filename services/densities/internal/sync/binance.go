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

type binanceSymbolResponse struct {
	Symbol    string `json:"symbol"`
	Status    string `json:"status"`
	BaseAsset string `json:"base_asset"`
	TickSize  string `json:"tick_size"`
}

type binanceSymbolEvent struct {
	Symbol     string `json:"symbol"`
	Status     string `json:"status"`
	BaseAsset  string `json:"base_asset"`
	TickSize   string `json:"tick_size"`
	HasFutures bool   `json:"has_futures"`
}

type BinanceSync struct {
	symbolsAPIURL string
	marketType    string
	futuresOnly   bool
	repo          *database.BinanceSymbolRepo
	httpClient    *http.Client

	subMu       sync.RWMutex
	subscribers []chan<- SymbolChange
}

func NewBinanceSync(symbolsAPIURL, marketType string, futuresOnly bool, repo *database.BinanceSymbolRepo) *BinanceSync {
	return &BinanceSync{
		symbolsAPIURL: symbolsAPIURL,
		marketType:    marketType,
		futuresOnly:   futuresOnly,
		repo:          repo,
		httpClient:    &http.Client{},
	}
}

func (s *BinanceSync) OnChange() <-chan SymbolChange {
	ch := make(chan SymbolChange, 64)
	s.subMu.Lock()
	s.subscribers = append(s.subscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *BinanceSync) InitialLoad(ctx context.Context) {
	url := fmt.Sprintf("%s/api/v1/symbols/binance/%s", s.symbolsAPIURL, s.marketType)
	if s.futuresOnly {
		url += "?has_futures=true"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		slog.Error("binance initial load: create request failed", "error", err)
		return
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		slog.Error("binance initial load: fetch failed", "error", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Error("binance initial load: unexpected status", "status", resp.StatusCode)
		return
	}

	var symbols []binanceSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		slog.Error("binance initial load: decode failed", "error", err)
		return
	}

	if err := s.repo.DeleteAll(ctx); err != nil {
		slog.Error("binance initial load: delete failed", "error", err)
		return
	}

	rows := make([]database.BinanceSymbol, len(symbols))
	for i, sym := range symbols {
		rows[i] = database.BinanceSymbol{
			Symbol:    sym.Symbol,
			Status:    sym.Status,
			TickSize:  sym.TickSize,
			BaseAsset: sym.BaseAsset,
		}
	}

	if err := s.repo.Upsert(ctx, rows); err != nil {
		slog.Error("binance initial load: upsert failed", "error", err)
		return
	}

	slog.Info("binance initial load complete", "market", s.marketType, "count", len(rows))
}

func (s *BinanceSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	subject := fmt.Sprintf("symbol.updated.binance.%s", s.marketType)
	return nc.Subscribe(subject, func(msg *nats.Msg) {
		var event binanceSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("binance symbol event: unmarshal failed", "error", err)
			return
		}

		err := s.repo.Upsert(context.Background(), []database.BinanceSymbol{
			{Symbol: event.Symbol, Status: event.Status, TickSize: event.TickSize, BaseAsset: event.BaseAsset},
		})
		if err != nil {
			slog.Error("binance symbol event: upsert failed", "symbol", event.Symbol, "error", err)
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

		slog.Debug("binance symbol updated", "symbol", event.Symbol, "status", event.Status)
	})
}

func (s *BinanceSync) notify(change SymbolChange) {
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
