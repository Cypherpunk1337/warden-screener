package stream

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"sync"
	"time"

	bitgetfutures "warden/exchange-clients/bitget/futures"
	"warden/exchange-clients/config"
)

type BitgetFuturesStreamManager struct {
	wsURL          string
	symbolsPerConn int
	intervals      []string
	activeSymbols  func() []string
	onCandle       func(bitgetfutures.KlineUpdate) error
	proxies        []*url.URL

	mu      sync.Mutex
	ctx     context.Context
	started bool
	pending []string
	batches []*bitgetFuturesBatch
}

type bitgetFuturesBatch struct {
	symbols []string
	proxy   *url.URL
	cancel  context.CancelFunc
}

func NewBitgetFuturesStreamManager(wsURL string, symbolsPerConn int, intervals []string, activeSymbols func() []string, onCandle func(bitgetfutures.KlineUpdate) error, proxies []*url.URL) *BitgetFuturesStreamManager {
	return &BitgetFuturesStreamManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		intervals:      intervals,
		activeSymbols:  activeSymbols,
		onCandle:       onCandle,
		proxies:        proxies,
	}
}

func (m *BitgetFuturesStreamManager) Run(ctx context.Context, symbols []string) {
	m.mu.Lock()
	m.ctx = ctx
	m.started = true
	all := mergeSymbols(symbols, m.pending)
	m.pending = nil

	batches := splitBatches(all, m.symbolsPerConn)

	m.batches = make([]*bitgetFuturesBatch, len(batches))
	for i, batch := range batches {
		batchCtx, cancel := context.WithCancel(ctx)
		m.batches[i] = &bitgetFuturesBatch{symbols: batch, proxy: m.proxyFor(i), cancel: cancel}
		go m.runBatch(batchCtx, batch, m.batches[i].proxy)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *BitgetFuturesStreamManager) AddSymbol(ctx context.Context, symbol string) {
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
	m.batches = append(m.batches, &bitgetFuturesBatch{
		symbols: []string{symbol},
		proxy:   proxy,
		cancel:  cancel,
	})
	go m.runBatch(batchCtx, []string{symbol}, proxy)
}

func (m *BitgetFuturesStreamManager) RemoveSymbol(symbol string) {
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

func (m *BitgetFuturesStreamManager) proxyFor(batch int) *url.URL {
	if len(m.proxies) == 0 {
		return nil
	}
	return m.proxies[batch%len(m.proxies)]
}

func (m *BitgetFuturesStreamManager) runBatch(ctx context.Context, symbols []string, proxy *url.URL) {
	backoff := time.Second
	retry := false
	for {
		if ctx.Err() != nil {
			return
		}
		active := retainActive(symbols, m.activeSymbols())
		if len(active) == 0 {
			slog.Info("bitget futures kline batch has no active symbols, stopping", "symbols", len(symbols))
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
		slog.Error("bitget futures kline stream disconnected", "intervals", m.intervals, "symbols", len(active), "error", err, "backoff", backoff)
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

func (m *BitgetFuturesStreamManager) streamBatch(ctx context.Context, symbols []string, proxy *url.URL, retry bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	stream := bitgetfutures.NewKlineStream(config.MarketConfig{WsBaseURL: m.wsURL, WsProxy: proxy})
	ch, err := stream.Subscribe(ctx, symbols, m.intervals)
	if err != nil && proxy != nil && ctx.Err() == nil {
		slog.Warn("bitget futures kline proxy dial failed, connecting directly", "proxy", proxy.Host, "error", err)
		stream = bitgetfutures.NewKlineStream(config.MarketConfig{WsBaseURL: m.wsURL})
		ch, err = stream.Subscribe(ctx, symbols, m.intervals)
	}
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("bitget futures kline stream reconnected", "intervals", m.intervals, "symbols", len(symbols))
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
			if err := m.onCandle(update); err != nil {
				return fmt.Errorf("handle closed candle: %w", err)
			}
		case err := <-stream.Err():
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
