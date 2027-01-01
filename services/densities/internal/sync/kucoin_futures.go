package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"sync"

	"github.com/nats-io/nats.go"
	"warden/services/densities/internal/database"
)

type KucoinFuturesChange struct {
	Symbol     string
	Active     bool
	Multiplier float64
}

type kucoinFuturesSymbolResponse struct {
	Symbol     string `json:"symbol"`
	BaseAsset  string `json:"base_asset"`
	Status     string `json:"status"`
	TickSize   string `json:"tick_size"`
	Multiplier string `json:"multiplier"`
}

type kucoinFuturesSymbolEvent struct {
	Symbol     string `json:"symbol"`
	BaseAsset  string `json:"base_asset"`
	Status     string `json:"status"`
	TickSize   string `json:"tick_size"`
	Multiplier string `json:"multiplier"`
}

type KucoinFuturesSync struct {
	symbolsAPIURL string
	repo          *database.KucoinFuturesSymbolRepo
	httpClient    *http.Client

	subMu                sync.RWMutex
	subscribers          []chan<- SymbolChange
	orderbookSubscribers []chan<- KucoinFuturesChange
}

func NewKucoinFuturesSync(symbolsAPIURL string, repo *database.KucoinFuturesSymbolRepo) *KucoinFuturesSync {
	return &KucoinFuturesSync{
		symbolsAPIURL: symbolsAPIURL,
		repo:          repo,
		httpClient:    &http.Client{},
	}
}

func (s *KucoinFuturesSync) OnChange() <-chan SymbolChange {
	ch := make(chan SymbolChange, 64)
	s.subMu.Lock()
	s.subscribers = append(s.subscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *KucoinFuturesSync) OnOrderbookChange() <-chan KucoinFuturesChange {
	ch := make(chan KucoinFuturesChange, 64)
	s.subMu.Lock()
	s.orderbookSubscribers = append(s.orderbookSubscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *KucoinFuturesSync) InitialLoad(ctx context.Context) {
	url := fmt.Sprintf("%s/api/v1/symbols/kucoin/futures", s.symbolsAPIURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		slog.Error("kucoin futures initial load: create request failed", "error", err)
		return
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		slog.Error("kucoin futures initial load: fetch failed", "error", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Error("kucoin futures initial load: unexpected status", "status", resp.StatusCode)
		return
	}

	var symbols []kucoinFuturesSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		slog.Error("kucoin futures initial load: decode failed", "error", err)
		return
	}

	rows := make([]database.KucoinFuturesSymbol, len(symbols))
	for i, sym := range symbols {
		baseAsset := sym.BaseAsset
		if baseAsset == "XBT" {
			baseAsset = "BTC"
		}
		rows[i] = database.KucoinFuturesSymbol{
			Symbol:     sym.Symbol,
			BaseAsset:  baseAsset,
			Status:     sym.Status,
			TickSize:   sym.TickSize,
			Multiplier: sym.Multiplier,
		}
	}

	if err := s.repo.DeleteAll(ctx); err != nil {
		slog.Error("kucoin futures initial load: delete failed", "error", err)
		return
	}

	if err := s.repo.Upsert(ctx, rows); err != nil {
		slog.Error("kucoin futures initial load: upsert failed", "error", err)
		return
	}

	slog.Info("kucoin futures initial load complete", "count", len(rows))
}

func (s *KucoinFuturesSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	return nc.Subscribe("symbol.updated.kucoin.futures", func(msg *nats.Msg) {
		var event kucoinFuturesSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("kucoin futures symbol event: unmarshal failed", "error", err)
			return
		}

		baseAsset := event.BaseAsset
		if baseAsset == "XBT" {
			baseAsset = "BTC"
		}

		err := s.repo.Upsert(context.Background(), []database.KucoinFuturesSymbol{
			{
				Symbol:     event.Symbol,
				BaseAsset:  baseAsset,
				Status:     event.Status,
				TickSize:   event.TickSize,
				Multiplier: event.Multiplier,
			},
		})
		if err != nil {
			slog.Error("kucoin futures symbol event: upsert failed", "symbol", event.Symbol, "error", err)
			return
		}

		active := event.Status == "Open"
		s.notify(SymbolChange{
			Symbol:    event.Symbol,
			BaseAsset: baseAsset,
			Active:    active,
		})

		var mult float64
		if event.Multiplier != "" {
			mult, _ = strconv.ParseFloat(event.Multiplier, 64)
		}
		s.notifyOrderbook(KucoinFuturesChange{
			Symbol:     event.Symbol,
			Active:     active,
			Multiplier: mult,
		})

		slog.Debug("kucoin futures symbol updated", "symbol", event.Symbol, "status", event.Status)
	})
}

func (s *KucoinFuturesSync) notify(change SymbolChange) {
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

func (s *KucoinFuturesSync) notifyOrderbook(change KucoinFuturesChange) {
	s.subMu.RLock()
	subs := s.orderbookSubscribers
	s.subMu.RUnlock()
	for _, ch := range subs {
		select {
		case ch <- change:
		default:
			slog.Warn("orderbook change channel full, dropping", "symbol", change.Symbol)
		}
	}
}
