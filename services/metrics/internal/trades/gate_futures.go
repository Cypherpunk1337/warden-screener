package trades

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"warden/exchange-clients/config"
	gatefutures "warden/exchange-clients/gate/futures"
)

type gateFuturesBatch struct {
	symbols []string
	cancel  context.CancelFunc
}

type GateFuturesTradeManager struct {
	wsURL          string
	symbolsPerConn int
	multiplier     func(symbol string) float64
	onTrade        func(symbol string, price, qty float64, isBuy bool, ts time.Time)

	mu      sync.Mutex
	ctx     context.Context
	started bool
	pending []string
	batches []*gateFuturesBatch
}

func NewGateFuturesTradeManager(wsURL string, symbolsPerConn int, multiplier func(symbol string) float64, onTrade func(symbol string, price, qty float64, isBuy bool, ts time.Time)) *GateFuturesTradeManager {
	return &GateFuturesTradeManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		multiplier:     multiplier,
		onTrade:        onTrade,
	}
}

func (m *GateFuturesTradeManager) Run(ctx context.Context, symbols []string) {
	m.mu.Lock()
	m.ctx = ctx
	m.started = true
	all := append(append([]string{}, symbols...), m.pending...)
	m.pending = nil

	batches := splitBatches(all, m.symbolsPerConn)
	slog.Info("gate trade stream starting", "connections", len(batches), "symbols", len(all), "symbols_per_conn", m.symbolsPerConn)

	m.batches = make([]*gateFuturesBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &gateFuturesBatch{symbols: batch, cancel: cancel}
		go m.runBatch(batchCtx, batch)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *GateFuturesTradeManager) AddSymbol(ctx context.Context, symbol string) {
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
	m.batches = append(m.batches, &gateFuturesBatch{symbols: []string{symbol}, cancel: cancel})
	go m.runBatch(batchCtx, []string{symbol})
}

func (m *GateFuturesTradeManager) RemoveSymbol(symbol string) {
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

func (m *GateFuturesTradeManager) runBatch(ctx context.Context, symbols []string) {
	backoff := time.Second
	retry := false
	for {
		if ctx.Err() != nil {
			return
		}
		start := time.Now()
		err := m.streamBatch(ctx, symbols, retry)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		slog.Error("gate trade stream disconnected", "symbols", len(symbols), "error", err, "backoff", backoff)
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

func (m *GateFuturesTradeManager) streamBatch(ctx context.Context, symbols []string, retry bool) error {
	stream := gatefutures.NewTradeStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("gate trade stream reconnected", "symbols", len(symbols))
	}
	defer stream.Close()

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
			mul := m.multiplier(trade.Symbol)
			if mul <= 0 {
				continue
			}
			m.onTrade(trade.Symbol, trade.Price, math.Abs(trade.Size)*mul, trade.Size > 0, trade.Timestamp)
		case err := <-stream.Err():
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
