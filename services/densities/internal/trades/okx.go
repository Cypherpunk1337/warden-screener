package trades

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"warden/exchange-clients/config"
	okxspot "warden/exchange-clients/okx/spot"
	okxswap "warden/exchange-clients/okx/swap"
)

type OkxSwapStreamManager struct {
	wsURL          string
	symbolsPerConn int
	multiplier     func(symbol string) float64
	onTrade        func(symbol string, price, qty float64, isBuy bool, ts time.Time)

	mu      sync.Mutex
	ctx     context.Context
	batches []*okxSwapBatch
}

type okxSwapBatch struct {
	symbols []string
	cancel  context.CancelFunc
}

func NewOkxSwapStreamManager(
	wsURL string,
	symbolsPerConn int,
	multiplier func(symbol string) float64,
	onTrade func(symbol string, price, qty float64, isBuy bool, ts time.Time),
) *OkxSwapStreamManager {
	return &OkxSwapStreamManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		multiplier:     multiplier,
		onTrade:        onTrade,
	}
}

func (m *OkxSwapStreamManager) Run(ctx context.Context, symbols []string) {
	batches := splitBatches(symbols, m.symbolsPerConn)
	slog.Info("okx swap trade stream starting", "connections", len(batches), "symbols", len(symbols), "symbols_per_conn", m.symbolsPerConn)

	m.mu.Lock()
	m.ctx = ctx
	m.batches = make([]*okxSwapBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &okxSwapBatch{symbols: batch, cancel: cancel}
		go m.runBatch(batchCtx, batch)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *OkxSwapStreamManager) AddSymbol(ctx context.Context, symbol string) {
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
	m.batches = append(m.batches, &okxSwapBatch{
		symbols: []string{symbol},
		cancel:  cancel,
	})
	go m.runBatch(batchCtx, []string{symbol})
}

func (m *OkxSwapStreamManager) RemoveSymbol(symbol string) {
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

func (m *OkxSwapStreamManager) runBatch(ctx context.Context, symbols []string) {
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
		slog.Error("okx swap trade stream disconnected", "symbols", len(symbols), "error", err, "backoff", backoff)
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

func (m *OkxSwapStreamManager) streamBatch(ctx context.Context, symbols []string, retry bool) error {
	stream := okxswap.NewTradeStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("okx swap trade stream reconnected", "symbols", len(symbols))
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
			qty := trade.Qty * mul
			m.onTrade(trade.Symbol, trade.Price, qty, trade.Side == "buy", trade.Timestamp)
		case err := <-stream.Err():
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

type OkxSpotStreamManager struct {
	wsURL          string
	symbolsPerConn int
	onTrade        func(symbol string, price, qty float64, isBuy bool, ts time.Time)

	mu      sync.Mutex
	ctx     context.Context
	batches []*okxSpotBatch
}

type okxSpotBatch struct {
	symbols []string
	cancel  context.CancelFunc
}

func NewOkxSpotStreamManager(
	wsURL string,
	symbolsPerConn int,
	onTrade func(symbol string, price, qty float64, isBuy bool, ts time.Time),
) *OkxSpotStreamManager {
	return &OkxSpotStreamManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		onTrade:        onTrade,
	}
}

func (m *OkxSpotStreamManager) Run(ctx context.Context, symbols []string) {
	batches := splitBatches(symbols, m.symbolsPerConn)
	slog.Info("okx spot trade stream starting", "connections", len(batches), "symbols", len(symbols), "symbols_per_conn", m.symbolsPerConn)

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

func (m *OkxSpotStreamManager) AddSymbol(ctx context.Context, symbol string) {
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

func (m *OkxSpotStreamManager) RemoveSymbol(symbol string) {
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

func (m *OkxSpotStreamManager) runBatch(ctx context.Context, symbols []string) {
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
		slog.Error("okx spot trade stream disconnected", "symbols", len(symbols), "error", err, "backoff", backoff)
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

func (m *OkxSpotStreamManager) streamBatch(ctx context.Context, symbols []string, retry bool) error {
	stream := okxspot.NewTradeStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("okx spot trade stream reconnected", "symbols", len(symbols))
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
			m.onTrade(trade.Symbol, trade.Price, trade.Qty, trade.Side == "buy", trade.Timestamp)
		case err := <-stream.Err():
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
