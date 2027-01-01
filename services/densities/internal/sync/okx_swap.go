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

type OkxSwapChange struct {
	Symbol     string
	Active     bool
	Multiplier float64
}

type okxSwapSymbolResponse struct {
	Symbol     string `json:"symbol"`
	BaseAsset  string `json:"base_asset"`
	Status     string `json:"status"`
	TickSize   string `json:"tick_size"`
	Multiplier string `json:"multiplier"`
}

type okxSwapSymbolEvent struct {
	Symbol     string `json:"symbol"`
	BaseAsset  string `json:"base_asset"`
	Status     string `json:"status"`
	TickSize   string `json:"tick_size"`
	Multiplier string `json:"multiplier"`
}

type OkxSwapSync struct {
	symbolsAPIURL string
	repo          *database.OkxSwapSymbolRepo
	httpClient    *http.Client

	subMu                sync.RWMutex
	subscribers          []chan<- SymbolChange
	orderbookSubscribers []chan<- OkxSwapChange
}

func NewOkxSwapSync(symbolsAPIURL string, repo *database.OkxSwapSymbolRepo) *OkxSwapSync {
	return &OkxSwapSync{
		symbolsAPIURL: symbolsAPIURL,
		repo:          repo,
		httpClient:    &http.Client{},
	}
}

func (s *OkxSwapSync) OnChange() <-chan SymbolChange {
	ch := make(chan SymbolChange, 64)
	s.subMu.Lock()
	s.subscribers = append(s.subscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *OkxSwapSync) OnOrderbookChange() <-chan OkxSwapChange {
	ch := make(chan OkxSwapChange, 64)
	s.subMu.Lock()
	s.orderbookSubscribers = append(s.orderbookSubscribers, ch)
	s.subMu.Unlock()
	return ch
}

func (s *OkxSwapSync) InitialLoad(ctx context.Context) {
	url := fmt.Sprintf("%s/api/v1/symbols/okx/swap", s.symbolsAPIURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		slog.Error("okx swap initial load: create request failed", "error", err)
		return
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		slog.Error("okx swap initial load: fetch failed", "error", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Error("okx swap initial load: unexpected status", "status", resp.StatusCode)
		return
	}

	var symbols []okxSwapSymbolResponse
	if err := json.NewDecoder(resp.Body).Decode(&symbols); err != nil {
		slog.Error("okx swap initial load: decode failed", "error", err)
		return
	}

	if err := s.repo.DeleteAll(ctx); err != nil {
		slog.Error("okx swap initial load: delete failed", "error", err)
		return
	}

	rows := make([]database.OkxSwapSymbol, len(symbols))
	for i, sym := range symbols {
		rows[i] = database.OkxSwapSymbol{
			Symbol:     sym.Symbol,
			BaseAsset:  sym.BaseAsset,
			Status:     sym.Status,
			TickSize:   sym.TickSize,
			Multiplier: sym.Multiplier,
		}
	}

	if err := s.repo.Upsert(ctx, rows); err != nil {
		slog.Error("okx swap initial load: upsert failed", "error", err)
		return
	}

	slog.Info("okx swap initial load complete", "count", len(rows))
}

func (s *OkxSwapSync) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	return nc.Subscribe("symbol.updated.okx.swap", func(msg *nats.Msg) {
		var event okxSwapSymbolEvent
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			slog.Error("okx swap symbol event: unmarshal failed", "error", err)
			return
		}

		err := s.repo.Upsert(context.Background(), []database.OkxSwapSymbol{
			{
				Symbol:     event.Symbol,
				BaseAsset:  event.BaseAsset,
				Status:     event.Status,
				TickSize:   event.TickSize,
				Multiplier: event.Multiplier,
			},
		})
		if err != nil {
			slog.Error("okx swap symbol event: upsert failed", "symbol", event.Symbol, "error", err)
			return
		}

		active := event.Status == "live"
		s.notify(SymbolChange{
			Symbol:    event.Symbol,
			BaseAsset: event.BaseAsset,
			Active:    active,
		})

		var mult float64
		if event.Multiplier != "" {
			mult, _ = strconv.ParseFloat(event.Multiplier, 64)
		}
		s.notifyOrderbook(OkxSwapChange{
			Symbol:     event.Symbol,
			Active:     active,
			Multiplier: mult,
		})

		slog.Debug("okx swap symbol updated", "symbol", event.Symbol, "status", event.Status)
	})
}

func (s *OkxSwapSync) notify(change SymbolChange) {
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

func (s *OkxSwapSync) notifyOrderbook(change OkxSwapChange) {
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
