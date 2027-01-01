package stream

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	binancespot "warden/exchange-clients/binance/spot"
	"warden/exchange-clients/config"
)

const binanceSpotReconnectInterval = 23 * time.Hour

type BinanceSpotStreamManager struct {
	wsURL          string
	symbolsPerConn int
	intervals      []string
	activeSymbols  func() []string
	onCandle       func(binancespot.KlineUpdate) error

	mu      sync.Mutex
	ctx     context.Context
	started bool
	pending []string
	batches []*binanceSpotBatch
}

type binanceSpotBatch struct {
	symbols []string
	cancel  context.CancelFunc
}

func NewBinanceSpotStreamManager(wsURL string, symbolsPerConn int, intervals []string, activeSymbols func() []string, onCandle func(binancespot.KlineUpdate) error) *BinanceSpotStreamManager {
	return &BinanceSpotStreamManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		intervals:      intervals,
		activeSymbols:  activeSymbols,
		onCandle:       onCandle,
	}
}

func (m *BinanceSpotStreamManager) Run(ctx context.Context, symbols []string) {
	m.mu.Lock()
	m.ctx = ctx
	m.started = true
	all := mergeSymbols(symbols, m.pending)
	m.pending = nil

	batches := splitBatchesSpot(all, m.symbolsPerConn)

	m.batches = make([]*binanceSpotBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &binanceSpotBatch{symbols: batch, cancel: cancel}
		for _, interval := range m.intervals {
			go m.runBatch(batchCtx, batch, interval)
		}
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *BinanceSpotStreamManager) AddSymbol(ctx context.Context, symbol string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.started {
		m.pending = mergeSymbols(m.pending, []string{symbol})
		return
	}

	for _, b := range m.batches {
		for _, s := range b.symbols {
			if s != symbol {
				continue
			}
			b.cancel()
			batchCtx, cancel := context.WithCancel(ctx)
			b.cancel = cancel
			for _, interval := range m.intervals {
				go m.runBatch(batchCtx, b.symbols, interval)
			}
			return
		}
	}

	for _, b := range m.batches {
		if len(b.symbols) < m.symbolsPerConn {
			b.cancel()
			b.symbols = append(b.symbols, symbol)
			batchCtx, cancel := context.WithCancel(ctx)
			b.cancel = cancel
			for _, interval := range m.intervals {
				go m.runBatch(batchCtx, b.symbols, interval)
			}
			return
		}
	}

	batchCtx, cancel := context.WithCancel(ctx)
	m.batches = append(m.batches, &binanceSpotBatch{
		symbols: []string{symbol},
		cancel:  cancel,
	})
	for _, interval := range m.intervals {
		go m.runBatch(batchCtx, []string{symbol}, interval)
	}
}

func (m *BinanceSpotStreamManager) RemoveSymbol(symbol string) {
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
			for _, interval := range m.intervals {
				go m.runBatch(batchCtx, b.symbols, interval)
			}
		}
	}
}

func (m *BinanceSpotStreamManager) runBatch(ctx context.Context, symbols []string, interval string) {
	backoff := time.Second
	retry := false
	for {
		if ctx.Err() != nil {
			return
		}
		active := retainActive(symbols, m.activeSymbols())
		if len(active) == 0 {
			slog.Info("binance kline batch has no active symbols, stopping", "interval", interval, "symbols", len(symbols))
			return
		}
		lower := make([]string, len(active))
		for i, s := range active {
			lower[i] = strings.ToLower(s)
		}

		start := time.Now()
		err := m.streamBatch(ctx, lower, interval, retry)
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
		slog.Error("binance kline stream disconnected", "interval", interval, "symbols", len(lower), "error", err, "backoff", backoff)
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

func (m *BinanceSpotStreamManager) streamBatch(ctx context.Context, symbols []string, interval string, retry bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	stream := binancespot.NewClosedKlineStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols, interval)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("binance kline stream reconnected", "interval", interval, "symbols", len(symbols))
	}
	defer stream.Close()

	reconnect := time.After(binanceSpotReconnectInterval)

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
			if update.IsClosed {
				if err := m.onCandle(update); err != nil {
					return fmt.Errorf("handle closed candle: %w", err)
				}
			}
		case err := <-stream.Err():
			return err
		case <-reconnect:
			slog.Info("binance proactive reconnect", "interval", interval, "symbols", len(symbols))
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func splitBatchesSpot(symbols []string, batchSize int) [][]string {
	var batches [][]string
	for i := 0; i < len(symbols); i += batchSize {
		end := i + batchSize
		if end > len(symbols) {
			end = len(symbols)
		}
		batches = append(batches, symbols[i:end])
	}
	return batches
}
