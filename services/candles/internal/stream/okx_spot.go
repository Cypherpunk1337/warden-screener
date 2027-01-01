package stream

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"warden/exchange-clients/config"
	okxspot "warden/exchange-clients/okx/spot"
)

type OkxSpotStreamManager struct {
	wsURL          string
	symbolsPerConn int
	intervals      []string
	activeSymbols  func() []string
	onCandle       func(okxspot.KlineUpdate) error

	mu      sync.Mutex
	ctx     context.Context
	started bool
	pending []string
	batches []*okxSpotBatch
}

type okxSpotBatch struct {
	symbols []string
	cancel  context.CancelFunc
}

func NewOkxSpotStreamManager(wsURL string, symbolsPerConn int, intervals []string, activeSymbols func() []string, onCandle func(okxspot.KlineUpdate) error) *OkxSpotStreamManager {
	return &OkxSpotStreamManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		intervals:      intervals,
		activeSymbols:  activeSymbols,
		onCandle:       onCandle,
	}
}

func (m *OkxSpotStreamManager) Run(ctx context.Context, symbols []string) {
	m.mu.Lock()
	m.ctx = ctx
	m.started = true
	all := mergeSymbols(symbols, m.pending)
	m.pending = nil

	batches := splitBatches(all, m.symbolsPerConn)

	m.batches = make([]*okxSpotBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &okxSpotBatch{symbols: batch, cancel: cancel}
		for _, interval := range m.intervals {
			go m.runBatch(batchCtx, batch, interval)
		}
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *OkxSpotStreamManager) AddSymbol(ctx context.Context, symbol string) {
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
	m.batches = append(m.batches, &okxSpotBatch{
		symbols: []string{symbol},
		cancel:  cancel,
	})
	for _, interval := range m.intervals {
		go m.runBatch(batchCtx, []string{symbol}, interval)
	}
}

func (m *OkxSpotStreamManager) RemoveSymbol(symbol string) {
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

func (m *OkxSpotStreamManager) runBatch(ctx context.Context, symbols []string, interval string) {
	backoff := time.Second
	retry := false
	for {
		if ctx.Err() != nil {
			return
		}
		active := retainActive(symbols, m.activeSymbols())
		if len(active) == 0 {
			slog.Info("okx kline batch has no active symbols, stopping", "interval", interval, "symbols", len(symbols))
			return
		}

		start := time.Now()
		err := m.streamBatch(ctx, active, interval, retry)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		slog.Error("okx kline stream disconnected", "interval", interval, "symbols", len(active), "error", err, "backoff", backoff)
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

func (m *OkxSpotStreamManager) streamBatch(ctx context.Context, symbols []string, interval string, retry bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	stream := okxspot.NewClosedKlineStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols, interval)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("okx kline stream reconnected", "interval", interval, "symbols", len(symbols))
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
			if update.IsClosed {
				if err := m.onCandle(update); err != nil {
					return fmt.Errorf("handle closed candle: %w", err)
				}
			}
		case err := <-stream.Err():
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
