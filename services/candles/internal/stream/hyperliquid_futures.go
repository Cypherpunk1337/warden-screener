package stream

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"sync"
	"time"

	"warden/exchange-clients/config"
	hlfutures "warden/exchange-clients/hyperliquid/futures"
)

type HyperliquidFuturesStreamManager struct {
	wsURL          string
	symbolsPerConn int
	intervals      []string
	activeSymbols  func() []string
	onCandle       func(hlfutures.KlineUpdate) error
	quietDelay     time.Duration
	proxies        []*url.URL

	mu      sync.Mutex
	ctx     context.Context
	started bool
	pending []string
	batches []*hyperliquidFuturesBatch
}

type hyperliquidFuturesBatch struct {
	symbols []string
	proxy   *url.URL
	cancel  context.CancelFunc
}

func NewHyperliquidFuturesStreamManager(wsURL string, symbolsPerConn int, intervals []string, activeSymbols func() []string, onCandle func(hlfutures.KlineUpdate) error, quietDelay time.Duration, proxies []*url.URL) *HyperliquidFuturesStreamManager {
	return &HyperliquidFuturesStreamManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		intervals:      intervals,
		activeSymbols:  activeSymbols,
		onCandle:       onCandle,
		quietDelay:     quietDelay,
		proxies:        proxies,
	}
}

func (m *HyperliquidFuturesStreamManager) Run(ctx context.Context, symbols []string) {
	m.mu.Lock()
	m.ctx = ctx
	m.started = true
	all := mergeSymbols(symbols, m.pending)
	m.pending = nil

	batches := splitBatches(all, m.symbolsPerConn)

	m.batches = make([]*hyperliquidFuturesBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &hyperliquidFuturesBatch{symbols: batch, proxy: m.proxyFor(i), cancel: cancel}
		go m.runBatch(batchCtx, batch, m.batches[i].proxy)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *HyperliquidFuturesStreamManager) AddSymbol(ctx context.Context, symbol string) {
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
			go m.runBatch(batchCtx, b.symbols, b.proxy)
			return
		}
	}

	for _, b := range m.batches {
		if len(b.symbols) < m.symbolsPerConn {
			b.cancel()
			b.symbols = append(b.symbols, symbol)
			batchCtx, cancel := context.WithCancel(ctx)
			b.cancel = cancel
			go m.runBatch(batchCtx, b.symbols, b.proxy)
			return
		}
	}

	batchCtx, cancel := context.WithCancel(ctx)
	proxy := m.proxyFor(len(m.batches))
	m.batches = append(m.batches, &hyperliquidFuturesBatch{
		symbols: []string{symbol},
		proxy:   proxy,
		cancel:  cancel,
	})
	go m.runBatch(batchCtx, []string{symbol}, proxy)
}

func (m *HyperliquidFuturesStreamManager) RemoveSymbol(symbol string) {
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
			go m.runBatch(batchCtx, b.symbols, b.proxy)
		}
	}
}

func (m *HyperliquidFuturesStreamManager) proxyFor(batch int) *url.URL {
	if len(m.proxies) == 0 {
		return nil
	}
	return m.proxies[batch%len(m.proxies)]
}

func (m *HyperliquidFuturesStreamManager) runBatch(ctx context.Context, symbols []string, proxy *url.URL) {
	backoff := time.Second
	retry := false
	for {
		if ctx.Err() != nil {
			return
		}
		active := retainActive(symbols, m.activeSymbols())
		if len(active) == 0 {
			slog.Info("hyperliquid futures kline batch has no active symbols, stopping", "symbols", len(symbols))
			return
		}

		start := time.Now()
		err := m.streamBatch(ctx, active, proxy, retry)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		slog.Error("hyperliquid futures kline stream disconnected", "intervals", m.intervals, "symbols", len(active), "error", err, "backoff", backoff)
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

func (m *HyperliquidFuturesStreamManager) streamBatch(ctx context.Context, symbols []string, proxy *url.URL, retry bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	stream := hlfutures.NewKlineStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx, symbols, m.intervals)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("hyperliquid futures kline stream reconnected", "intervals", m.intervals, "symbols", len(symbols))
	}
	defer stream.Close()

	tracker := newQuietTracker(m.intervals, hlfutures.IntervalMs, m.quietDelay)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	emit := func(candles []closedKline) error {
		for _, c := range candles {
			if err := m.onCandle(hlfutures.KlineUpdate{Symbol: c.symbol, Interval: c.interval, Kline: hlfutures.Kline(c.kline), IsClosed: true}); err != nil {
				return fmt.Errorf("handle closed candle: %w", err)
			}
		}
		return nil
	}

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
			if err := emit(tracker.update(update.Symbol, update.Interval, liveKline(update.Kline), update.IsClosed)); err != nil {
				return err
			}
		case now := <-ticker.C:
			if err := emit(tracker.sweep(now.UnixMilli())); err != nil {
				return err
			}
		case err := <-stream.Err():
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
