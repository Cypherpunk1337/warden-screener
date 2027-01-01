package trades

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"warden/exchange-clients/config"
	kucoinFutures "warden/exchange-clients/kucoin/futures"
	kucoinSpot "warden/exchange-clients/kucoin/spot"
)

type KucoinSpotStreamManager struct {
	wsURL          string
	symbolsPerConn int
	onTrade        func(symbol string, price, qty float64, isBuy bool, ts time.Time)

	mu      sync.Mutex
	ctx     context.Context
	batches []*kucoinBatch
}

type kucoinBatch struct {
	symbols []string
	cancel  context.CancelFunc
}

func NewKucoinSpotStreamManager(
	wsURL string,
	symbolsPerConn int,
	onTrade func(symbol string, price, qty float64, isBuy bool, ts time.Time),
) *KucoinSpotStreamManager {
	return &KucoinSpotStreamManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		onTrade:        onTrade,
	}
}

func (m *KucoinSpotStreamManager) Run(ctx context.Context, symbols []string) {
	uppers := make([]string, len(symbols))
	for i, s := range symbols {
		uppers[i] = strings.ToUpper(s)
	}

	batches := splitBatches(uppers, m.symbolsPerConn)
	slog.Info("kucoin spot trade stream starting", "connections", len(batches), "symbols", len(uppers), "symbols_per_conn", m.symbolsPerConn)

	m.mu.Lock()
	m.ctx = ctx
	m.batches = make([]*kucoinBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &kucoinBatch{symbols: batch, cancel: cancel}
		go m.runBatch(batchCtx, batch)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *KucoinSpotStreamManager) AddSymbol(ctx context.Context, symbol string) {
	upper := strings.ToUpper(symbol)

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, b := range m.batches {
		if len(b.symbols) < m.symbolsPerConn {
			b.cancel()
			b.symbols = append(b.symbols, upper)
			batchCtx, cancel := context.WithCancel(ctx)
			b.cancel = cancel
			go m.runBatch(batchCtx, b.symbols)
			return
		}
	}

	batchCtx, cancel := context.WithCancel(ctx)
	m.batches = append(m.batches, &kucoinBatch{
		symbols: []string{upper},
		cancel:  cancel,
	})
	go m.runBatch(batchCtx, []string{upper})
}

func (m *KucoinSpotStreamManager) RemoveSymbol(symbol string) {
	upper := strings.ToUpper(symbol)

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, b := range m.batches {
		for i, s := range b.symbols {
			if s == upper {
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

func (m *KucoinSpotStreamManager) runBatch(ctx context.Context, symbols []string) {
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
		slog.Error("kucoin spot trade stream disconnected", "symbols", len(symbols), "error", err, "backoff", backoff)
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

func (m *KucoinSpotStreamManager) streamBatch(ctx context.Context, symbols []string, retry bool) error {
	stream := kucoinSpot.NewTradeStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("kucoin spot trade stream reconnected", "symbols", len(symbols))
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

type KucoinFuturesStreamManager struct {
	wsURL          string
	symbolsPerConn int
	multiplier     func(symbol string) float64
	onTrade        func(symbol string, price, qty float64, isBuy bool, ts time.Time)

	mu      sync.Mutex
	ctx     context.Context
	batches []*kucoinBatch
}

func NewKucoinFuturesStreamManager(
	wsURL string,
	symbolsPerConn int,
	multiplier func(symbol string) float64,
	onTrade func(symbol string, price, qty float64, isBuy bool, ts time.Time),
) *KucoinFuturesStreamManager {
	return &KucoinFuturesStreamManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		multiplier:     multiplier,
		onTrade:        onTrade,
	}
}

func (m *KucoinFuturesStreamManager) Run(ctx context.Context, symbols []string) {
	uppers := make([]string, len(symbols))
	for i, s := range symbols {
		uppers[i] = strings.ToUpper(s)
	}

	batches := splitBatches(uppers, m.symbolsPerConn)
	slog.Info("kucoin futures trade stream starting", "connections", len(batches), "symbols", len(uppers), "symbols_per_conn", m.symbolsPerConn)

	m.mu.Lock()
	m.ctx = ctx
	m.batches = make([]*kucoinBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &kucoinBatch{symbols: batch, cancel: cancel}
		go m.runBatch(batchCtx, batch)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *KucoinFuturesStreamManager) AddSymbol(ctx context.Context, symbol string) {
	upper := strings.ToUpper(symbol)

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, b := range m.batches {
		if len(b.symbols) < m.symbolsPerConn {
			b.cancel()
			b.symbols = append(b.symbols, upper)
			batchCtx, cancel := context.WithCancel(ctx)
			b.cancel = cancel
			go m.runBatch(batchCtx, b.symbols)
			return
		}
	}

	batchCtx, cancel := context.WithCancel(ctx)
	m.batches = append(m.batches, &kucoinBatch{
		symbols: []string{upper},
		cancel:  cancel,
	})
	go m.runBatch(batchCtx, []string{upper})
}

func (m *KucoinFuturesStreamManager) RemoveSymbol(symbol string) {
	upper := strings.ToUpper(symbol)

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, b := range m.batches {
		for i, s := range b.symbols {
			if s == upper {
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

func (m *KucoinFuturesStreamManager) runBatch(ctx context.Context, symbols []string) {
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
		slog.Error("kucoin futures trade stream disconnected", "symbols", len(symbols), "error", err, "backoff", backoff)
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

func (m *KucoinFuturesStreamManager) streamBatch(ctx context.Context, symbols []string, retry bool) error {
	stream := kucoinFutures.NewTradeStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("kucoin futures trade stream reconnected", "symbols", len(symbols))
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
