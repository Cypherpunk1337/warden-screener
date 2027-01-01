package trades

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"warden/exchange-clients/config"
	gatefutures "warden/exchange-clients/gate/futures"
	gatespot "warden/exchange-clients/gate/spot"
)

type GateSpotStreamManager struct {
	wsURL          string
	symbolsPerConn int
	onTrade        func(symbol string, price, qty float64, isBuy bool, ts time.Time)

	mu      sync.Mutex
	ctx     context.Context
	batches []*gateSpotBatch
}

type gateSpotBatch struct {
	symbols []string
	cancel  context.CancelFunc
}

func NewGateSpotStreamManager(
	wsURL string,
	symbolsPerConn int,
	onTrade func(symbol string, price, qty float64, isBuy bool, ts time.Time),
) *GateSpotStreamManager {
	return &GateSpotStreamManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		onTrade:        onTrade,
	}
}

func (m *GateSpotStreamManager) Run(ctx context.Context, symbols []string) {
	uppers := make([]string, len(symbols))
	for i, sym := range symbols {
		uppers[i] = strings.ToUpper(sym)
	}

	batches := splitBatches(uppers, m.symbolsPerConn)
	slog.Info("gate spot trade stream starting", "connections", len(batches), "symbols", len(uppers), "symbols_per_conn", m.symbolsPerConn)

	m.mu.Lock()
	m.ctx = ctx
	m.batches = make([]*gateSpotBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &gateSpotBatch{symbols: batch, cancel: cancel}
		go m.runBatch(batchCtx, batch)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *GateSpotStreamManager) AddSymbol(ctx context.Context, symbol string) {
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
	m.batches = append(m.batches, &gateSpotBatch{
		symbols: []string{upper},
		cancel:  cancel,
	})
	go m.runBatch(batchCtx, []string{upper})
}

func (m *GateSpotStreamManager) RemoveSymbol(symbol string) {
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

func (m *GateSpotStreamManager) runBatch(ctx context.Context, symbols []string) {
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
		slog.Error("gate spot trade stream disconnected", "symbols", len(symbols), "error", err, "backoff", backoff)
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

func (m *GateSpotStreamManager) streamBatch(ctx context.Context, symbols []string, retry bool) error {
	stream := gatespot.NewTradeStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("gate spot trade stream reconnected", "symbols", len(symbols))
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
			sym := strings.ToUpper(trade.Symbol)
			m.onTrade(sym, trade.Price, trade.Qty, trade.Side == "buy", trade.Timestamp)
		case err := <-stream.Err():
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

type GateFuturesStreamManager struct {
	wsURL          string
	symbolsPerConn int
	multiplier     func(symbol string) float64
	onTrade        func(symbol string, price, qty float64, isBuy bool, ts time.Time)

	mu      sync.Mutex
	ctx     context.Context
	batches []*gateFuturesBatch
}

type gateFuturesBatch struct {
	symbols []string
	cancel  context.CancelFunc
}

func NewGateFuturesStreamManager(
	wsURL string,
	symbolsPerConn int,
	multiplier func(symbol string) float64,
	onTrade func(symbol string, price, qty float64, isBuy bool, ts time.Time),
) *GateFuturesStreamManager {
	return &GateFuturesStreamManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		multiplier:     multiplier,
		onTrade:        onTrade,
	}
}

func (m *GateFuturesStreamManager) Run(ctx context.Context, symbols []string) {
	uppers := make([]string, len(symbols))
	for i, sym := range symbols {
		uppers[i] = strings.ToUpper(sym)
	}

	batches := splitBatches(uppers, m.symbolsPerConn)
	slog.Info("gate futures trade stream starting", "connections", len(batches), "symbols", len(uppers), "symbols_per_conn", m.symbolsPerConn)

	m.mu.Lock()
	m.ctx = ctx
	m.batches = make([]*gateFuturesBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &gateFuturesBatch{symbols: batch, cancel: cancel}
		go m.runBatch(batchCtx, batch)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *GateFuturesStreamManager) AddSymbol(ctx context.Context, symbol string) {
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
	m.batches = append(m.batches, &gateFuturesBatch{
		symbols: []string{upper},
		cancel:  cancel,
	})
	go m.runBatch(batchCtx, []string{upper})
}

func (m *GateFuturesStreamManager) RemoveSymbol(symbol string) {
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

func (m *GateFuturesStreamManager) runBatch(ctx context.Context, symbols []string) {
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
		slog.Error("gate futures trade stream disconnected", "symbols", len(symbols), "error", err, "backoff", backoff)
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

func (m *GateFuturesStreamManager) streamBatch(ctx context.Context, symbols []string, retry bool) error {
	stream := gatefutures.NewTradeStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("gate futures trade stream reconnected", "symbols", len(symbols))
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
			sym := strings.ToUpper(trade.Symbol)
			mul := m.multiplier(sym)
			if mul <= 0 {
				continue
			}
			size := trade.Size
			isBuy := size > 0
			if size < 0 {
				size = -size
			}
			qty := size * mul
			m.onTrade(sym, trade.Price, qty, isBuy, trade.Timestamp)
		case err := <-stream.Err():
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
