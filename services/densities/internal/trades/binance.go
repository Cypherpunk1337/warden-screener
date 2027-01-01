package trades

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	binanceFutures "warden/exchange-clients/binance/futures"
	binanceSpot "warden/exchange-clients/binance/spot"
	"warden/exchange-clients/config"
)

const binanceReconnectInterval = 23 * time.Hour

type BinanceFuturesStreamManager struct {
	wsURL          string
	symbolsPerConn int
	onTrade        func(symbol string, price, qty float64, isBuy bool, ts time.Time)

	mu      sync.Mutex
	ctx     context.Context
	batches []*binanceTradeBatch
}

type binanceTradeBatch struct {
	symbols []string
	cancel  context.CancelFunc
}

func NewBinanceFuturesStreamManager(wsURL string, symbolsPerConn int, onTrade func(symbol string, price, qty float64, isBuy bool, ts time.Time)) *BinanceFuturesStreamManager {
	return &BinanceFuturesStreamManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		onTrade:        onTrade,
	}
}

func (m *BinanceFuturesStreamManager) Run(ctx context.Context, symbols []string) {
	batches := splitBatches(symbols, m.symbolsPerConn)
	slog.Info("binance futures aggtrade stream starting", "connections", len(batches), "symbols", len(symbols), "symbols_per_conn", m.symbolsPerConn)

	m.mu.Lock()
	m.ctx = ctx
	m.batches = make([]*binanceTradeBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &binanceTradeBatch{symbols: batch, cancel: cancel}
		go m.runBatch(batchCtx, batch)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *BinanceFuturesStreamManager) AddSymbol(ctx context.Context, symbol string) {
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
	m.batches = append(m.batches, &binanceTradeBatch{
		symbols: []string{symbol},
		cancel:  cancel,
	})
	go m.runBatch(batchCtx, []string{symbol})
}

func (m *BinanceFuturesStreamManager) RemoveSymbol(symbol string) {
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

func (m *BinanceFuturesStreamManager) runBatch(ctx context.Context, symbols []string) {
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
		slog.Error("binance futures aggtrade stream disconnected", "symbols", len(symbols), "error", err, "backoff", backoff)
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

func (m *BinanceFuturesStreamManager) streamBatch(ctx context.Context, symbols []string, retry bool) error {
	stream := binanceFutures.NewAggTradeStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("binance futures aggtrade stream reconnected", "symbols", len(symbols))
	}
	defer stream.Close()

	reconnect := time.After(binanceReconnectInterval)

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
			slog.Info("binance futures proactive reconnect", "symbols", len(symbols))
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

type BinanceSpotStreamManager struct {
	wsURL          string
	symbolsPerConn int
	onTrade        func(symbol string, price, qty float64, isBuy bool, ts time.Time)

	mu      sync.Mutex
	ctx     context.Context
	batches []*binanceTradeBatch
}

func NewBinanceSpotStreamManager(wsURL string, symbolsPerConn int, onTrade func(symbol string, price, qty float64, isBuy bool, ts time.Time)) *BinanceSpotStreamManager {
	return &BinanceSpotStreamManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		onTrade:        onTrade,
	}
}

func (m *BinanceSpotStreamManager) Run(ctx context.Context, symbols []string) {
	batches := splitBatches(symbols, m.symbolsPerConn)
	slog.Info("binance spot aggtrade stream starting", "connections", len(batches), "symbols", len(symbols), "symbols_per_conn", m.symbolsPerConn)

	m.mu.Lock()
	m.ctx = ctx
	m.batches = make([]*binanceTradeBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &binanceTradeBatch{symbols: batch, cancel: cancel}
		go m.runBatch(batchCtx, batch)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *BinanceSpotStreamManager) AddSymbol(ctx context.Context, symbol string) {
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
	m.batches = append(m.batches, &binanceTradeBatch{
		symbols: []string{symbol},
		cancel:  cancel,
	})
	go m.runBatch(batchCtx, []string{symbol})
}

func (m *BinanceSpotStreamManager) RemoveSymbol(symbol string) {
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

func (m *BinanceSpotStreamManager) runBatch(ctx context.Context, symbols []string) {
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
		slog.Error("binance spot aggtrade stream disconnected", "symbols", len(symbols), "error", err, "backoff", backoff)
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

func (m *BinanceSpotStreamManager) streamBatch(ctx context.Context, symbols []string, retry bool) error {
	stream := binanceSpot.NewAggTradeStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("binance spot aggtrade stream reconnected", "symbols", len(symbols))
	}
	defer stream.Close()

	reconnect := time.After(binanceReconnectInterval)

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
			slog.Info("binance spot proactive reconnect", "symbols", len(symbols))
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
