package trades

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	asterspot "warden/exchange-clients/aster/spot"
	"warden/exchange-clients/config"
)

const asterSpotReconnectInterval = 23 * time.Hour

type asterSpotBatch struct {
	symbols []string
	cancel  context.CancelFunc
}

type AsterSpotTradeManager struct {
	wsURL          string
	symbolsPerConn int
	onTrade        func(symbol string, price, qty float64, isBuy bool, ts time.Time)

	mu      sync.Mutex
	ctx     context.Context
	started bool
	pending []string
	batches []*asterSpotBatch
}

func NewAsterSpotTradeManager(wsURL string, symbolsPerConn int, onTrade func(symbol string, price, qty float64, isBuy bool, ts time.Time)) *AsterSpotTradeManager {
	return &AsterSpotTradeManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		onTrade:        onTrade,
	}
}

func (m *AsterSpotTradeManager) Run(ctx context.Context, symbols []string) {
	m.mu.Lock()
	m.ctx = ctx
	m.started = true
	all := append(append([]string{}, symbols...), m.pending...)
	m.pending = nil

	batches := splitBatches(all, m.symbolsPerConn)
	slog.Info("aster spot aggtrade stream starting", "connections", len(batches), "symbols", len(all), "symbols_per_conn", m.symbolsPerConn)

	m.batches = make([]*asterSpotBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &asterSpotBatch{symbols: batch, cancel: cancel}
		go m.runBatch(batchCtx, batch)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *AsterSpotTradeManager) AddSymbol(ctx context.Context, symbol string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.started {
		m.pending = append(m.pending, symbol)
		return
	}

	for _, b := range m.batches {
		for _, s := range b.symbols {
			if s == symbol {
				return
			}
		}
	}

	for _, b := range m.batches {
		if len(b.symbols) < m.symbolsPerConn {
			b.cancel()
			b.symbols = append(b.symbols, symbol)
			batchCtx, cancel := context.WithCancel(ctx)
			b.cancel = cancel
			go m.runBatch(batchCtx, b.symbols)
			return
		}
	}

	batchCtx, cancel := context.WithCancel(ctx)
	m.batches = append(m.batches, &asterSpotBatch{symbols: []string{symbol}, cancel: cancel})
	go m.runBatch(batchCtx, []string{symbol})
}

func (m *AsterSpotTradeManager) RemoveSymbol(symbol string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i, s := range m.pending {
		if s == symbol {
			m.pending = append(m.pending[:i], m.pending[i+1:]...)
			break
		}
	}

	for _, b := range m.batches {
		kept := make([]string, 0, len(b.symbols))
		for _, s := range b.symbols {
			if s != symbol {
				kept = append(kept, s)
			}
		}
		if len(kept) == len(b.symbols) {
			continue
		}
		b.cancel()
		b.symbols = kept
		if len(b.symbols) > 0 {
			batchCtx, cancel := context.WithCancel(m.ctx)
			b.cancel = cancel
			go m.runBatch(batchCtx, b.symbols)
		}
		return
	}
}

func (m *AsterSpotTradeManager) runBatch(ctx context.Context, symbols []string) {
	lower := make([]string, len(symbols))
	for i, s := range symbols {
		lower[i] = strings.ToLower(s)
	}

	backoff := time.Second
	retry := false
	for {
		if ctx.Err() != nil {
			return
		}
		start := time.Now()
		err := m.streamBatch(ctx, lower, retry)
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			backoff = time.Second
			continue
		}
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		slog.Error("aster spot aggtrade stream disconnected", "symbols", len(symbols), "error", err, "backoff", backoff)
		retry = true
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > 60*time.Second {
			backoff = 60 * time.Second
		}
	}
}

func (m *AsterSpotTradeManager) streamBatch(ctx context.Context, symbols []string, retry bool) error {
	stream := asterspot.NewAggTradeStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("aster spot aggtrade stream reconnected", "symbols", len(symbols))
	}
	defer stream.Close()

	reconnect := time.After(asterSpotReconnectInterval)

	for {
		select {
		case trade, ok := <-ch:
			if !ok {
				select {
				case err := <-stream.Err():
					return err
				default:
					return fmt.Errorf("stream closed")
				}
			}
			m.onTrade(trade.Symbol, trade.Price, trade.Qty, !trade.IsBuyer, trade.Timestamp)
		case err := <-stream.Err():
			return err
		case <-reconnect:
			slog.Info("aster spot aggtrade proactive reconnect", "symbols", len(symbols))
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
