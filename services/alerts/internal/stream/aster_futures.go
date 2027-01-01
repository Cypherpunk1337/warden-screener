package stream

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"warden/exchange-clients/aster/futures"
	"warden/exchange-clients/config"
)

const asterFuturesReconnectInterval = 23 * time.Hour

type AsterFuturesTicker struct {
	wsURL          string
	symbolsPerConn int
	onTick         func(symbol string, price float64, ts time.Time)

	mu      sync.Mutex
	ctx     context.Context
	batches []*asterFuturesBatch
}

type asterFuturesBatch struct {
	symbols []string
	cancel  context.CancelFunc
}

func NewAsterFuturesTicker(wsURL string, symbolsPerConn int, onTick func(symbol string, price float64, ts time.Time)) *AsterFuturesTicker {
	return &AsterFuturesTicker{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		onTick:         onTick,
	}
}

func (m *AsterFuturesTicker) Run(ctx context.Context, symbols []string) {
	batches := splitBatches(symbols, m.symbolsPerConn)
	slog.Info("aster futures ticker stream starting", "connections", len(batches), "symbols", len(symbols), "symbols_per_conn", m.symbolsPerConn)

	m.mu.Lock()
	m.ctx = ctx
	m.batches = make([]*asterFuturesBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &asterFuturesBatch{symbols: batch, cancel: cancel}
		go m.runBatch(batchCtx, batch)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *AsterFuturesTicker) AddSymbol(ctx context.Context, symbol string) {
	m.mu.Lock()
	defer m.mu.Unlock()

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
	m.batches = append(m.batches, &asterFuturesBatch{
		symbols: []string{symbol},
		cancel:  cancel,
	})
	go m.runBatch(batchCtx, []string{symbol})
}

func (m *AsterFuturesTicker) RemoveSymbol(symbol string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, b := range m.batches {
		for i, s := range b.symbols {
			if s == symbol {
				b.cancel()
				b.symbols = append(b.symbols[:i], b.symbols[i+1:]...)
				if len(b.symbols) > 0 {
					batchCtx, cancel := context.WithCancel(m.ctx)
					b.cancel = cancel
					go m.runBatch(batchCtx, b.symbols)
				}
				return
			}
		}
	}
}

func (m *AsterFuturesTicker) runBatch(ctx context.Context, symbols []string) {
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
		slog.Error("aster futures ticker stream disconnected", "symbols", len(symbols), "error", err, "backoff", backoff)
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

func (m *AsterFuturesTicker) streamBatch(ctx context.Context, symbols []string, retry bool) error {
	stream := futures.NewTickerStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("aster futures ticker stream reconnected", "symbols", len(symbols))
	}
	defer stream.Close()

	reconnect := time.After(asterFuturesReconnectInterval)

	for {
		select {
		case update, ok := <-ch:
			if !ok {
				select {
				case err := <-stream.Err():
					return err
				default:
					return fmt.Errorf("stream closed")
				}
			}
			if update.LastPrice > 0 {
				m.onTick(update.Symbol, update.LastPrice, time.Now())
			}
		case err := <-stream.Err():
			return err
		case <-reconnect:
			slog.Info("aster futures ticker proactive reconnect", "symbols", len(symbols))
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
