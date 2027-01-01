package stream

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

type AsterSpotTickerManager struct {
	wsURL          string
	symbolsPerConn int
	activeSymbols  func() []string
	onTicker       func(symbol string, turnover24h, price24hPcnt float64)

	mu      sync.Mutex
	ctx     context.Context
	started bool
	pending []string
	batches []*asterSpotBatch
}

type asterSpotBatch struct {
	symbols []string
	cancel  context.CancelFunc
}

func NewAsterSpotTickerManager(wsURL string, symbolsPerConn int, activeSymbols func() []string, onTicker func(symbol string, turnover24h, price24hPcnt float64)) *AsterSpotTickerManager {
	return &AsterSpotTickerManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		activeSymbols:  activeSymbols,
		onTicker:       onTicker,
	}
}

func (m *AsterSpotTickerManager) Run(ctx context.Context, symbols []string) {
	m.mu.Lock()
	m.ctx = ctx
	m.started = true
	all := mergeSymbols(symbols, m.pending)
	m.pending = nil

	batches := splitBatches(all, m.symbolsPerConn)
	slog.Info("aster spot ticker stream starting", "connections", len(batches), "symbols", len(all), "symbols_per_conn", m.symbolsPerConn)

	m.batches = make([]*asterSpotBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &asterSpotBatch{symbols: batch, cancel: cancel}
		go m.runBatch(batchCtx, batch)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *AsterSpotTickerManager) AddSymbol(ctx context.Context, symbol string) {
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
			go m.runBatch(batchCtx, b.symbols)
			return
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
	m.batches = append(m.batches, &asterSpotBatch{
		symbols: []string{symbol},
		cancel:  cancel,
	})
	go m.runBatch(batchCtx, []string{symbol})
}

func (m *AsterSpotTickerManager) RemoveSymbol(symbol string) {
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
	}
}

func (m *AsterSpotTickerManager) runBatch(ctx context.Context, symbols []string) {
	backoff := time.Second
	retry := false
	for {
		if ctx.Err() != nil {
			return
		}
		active := retainActive(symbols, m.activeSymbols())
		if len(active) == 0 {
			slog.Info("aster spot ticker batch has no active symbols, stopping", "symbols", len(symbols))
			return
		}

		start := time.Now()
		err := m.streamBatch(ctx, active, retry)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		slog.Error("aster spot ticker stream disconnected", "symbols", len(active), "error", err, "backoff", backoff)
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

func (m *AsterSpotTickerManager) streamBatch(ctx context.Context, symbols []string, retry bool) error {
	lower := make([]string, len(symbols))
	for i, symbol := range symbols {
		lower[i] = strings.ToLower(symbol)
	}
	s := asterspot.NewTickerStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := s.Subscribe(ctx, lower)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("aster spot ticker stream reconnected", "symbols", len(symbols))
	}
	defer s.Close()

	for {
		select {
		case update, ok := <-ch:
			if !ok {
				select {
				case err := <-s.Err():
					return err
				default:
					return fmt.Errorf("stream closed")
				}
			}
			m.onTicker(update.Symbol, update.QuoteVolume, update.PriceChangePercent)
		case err := <-s.Err():
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
