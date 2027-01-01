package stream

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"warden/exchange-clients/config"
	"warden/exchange-clients/okx/spot"
)

type OkxSpotTicker struct {
	wsURL          string
	symbolsPerConn int
	onTick         func(symbol string, price float64, ts time.Time)

	mu      sync.Mutex
	ctx     context.Context
	batches []*okxSpotBatch
}

type okxSpotBatch struct {
	symbols []string
	cancel  context.CancelFunc
}

func NewOkxSpotTicker(wsURL string, symbolsPerConn int, onTick func(symbol string, price float64, ts time.Time)) *OkxSpotTicker {
	return &OkxSpotTicker{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		onTick:         onTick,
	}
}

func (m *OkxSpotTicker) Run(ctx context.Context, symbols []string) {
	batches := splitBatches(symbols, m.symbolsPerConn)
	slog.Info("okx spot ticker stream starting", "connections", len(batches), "symbols", len(symbols), "symbols_per_conn", m.symbolsPerConn)

	m.mu.Lock()
	m.ctx = ctx
	m.batches = make([]*okxSpotBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &okxSpotBatch{symbols: batch, cancel: cancel}
		go m.runBatch(batchCtx, batch)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *OkxSpotTicker) AddSymbol(ctx context.Context, symbol string) {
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
	m.batches = append(m.batches, &okxSpotBatch{
		symbols: []string{symbol},
		cancel:  cancel,
	})
	go m.runBatch(batchCtx, []string{symbol})
}

func (m *OkxSpotTicker) RemoveSymbol(symbol string) {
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

func (m *OkxSpotTicker) runBatch(ctx context.Context, symbols []string) {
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
		if err == nil {
			backoff = time.Second
			continue
		}
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		slog.Error("okx spot ticker stream disconnected", "symbols", len(symbols), "error", err, "backoff", backoff)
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

func (m *OkxSpotTicker) streamBatch(ctx context.Context, symbols []string, retry bool) error {
	stream := spot.NewTickerStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("okx spot ticker stream reconnected", "symbols", len(symbols))
	}
	defer stream.Close()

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
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
