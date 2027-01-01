package orderbook

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"warden/exchange-clients/bybit"
	"warden/exchange-clients/client"
	"warden/services/densities/internal/exchange"
	symbolsync "warden/services/densities/internal/sync"
)

type BybitLinearManager struct {
	wsURL       string
	depthLimit  int
	changes     <-chan symbolsync.SymbolChange
	onBookDelta func(BookDelta)

	mu    sync.RWMutex
	conn  *client.WSConn
	books map[string]*bybitLinearBook
}

type bybitLinearBook struct {
	bids      map[float64]float64
	asks      map[float64]float64
	bestBid   bestLevel
	bestAsk   bestLevel
	synced    bool
	bootstrap bool
}

func NewBybitLinearManager(wsURL string, depthLimit int, changes <-chan symbolsync.SymbolChange, onBookDelta func(BookDelta)) *BybitLinearManager {
	return &BybitLinearManager{
		wsURL:       wsURL,
		depthLimit:  depthLimit,
		changes:     changes,
		onBookDelta: onBookDelta,
		books:       make(map[string]*bybitLinearBook),
	}
}

func (m *BybitLinearManager) Run(ctx context.Context, symbols []string) {
	for _, sym := range symbols {
		upper := strings.ToUpper(sym)
		m.mu.Lock()
		m.books[upper] = &bybitLinearBook{
			bids: make(map[float64]float64),
			asks: make(map[float64]float64),
		}
		m.mu.Unlock()
	}

	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		start := time.Now()
		err := m.connectAndStream(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		slog.Error("bybit linear orderbook: stream disconnected, reconnecting", "error", err, "backoff", backoff)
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

func (m *BybitLinearManager) connectAndStream(ctx context.Context) error {
	connCtx, connCancel := context.WithCancel(ctx)
	defer connCancel()

	m.mu.Lock()
	symbols := make([]string, 0, len(m.books))
	for sym, b := range m.books {
		symbols = append(symbols, sym)
		b.bestBid = bestLevel{}
		b.bestAsk = bestLevel{}
		b.synced = false
		b.bootstrap = false
	}
	m.mu.Unlock()

	args := make([]string, len(symbols))
	for i, s := range symbols {
		args[i] = fmt.Sprintf("orderbook.1000.%s", s)
	}

	conn, err := client.DialWS(ctx, m.wsURL)
	if err != nil {
		return fmt.Errorf("ws connect: %w", err)
	}

	bybit.StartHeartbeat(connCtx, conn)

	m.mu.Lock()
	m.conn = conn
	m.mu.Unlock()

	defer func() {
		conn.Close()
		m.mu.Lock()
		m.conn = nil
		m.mu.Unlock()
	}()

	msgCh := make(chan []byte, client.StreamBuffer)
	var readErr error
	go func() {
		defer close(msgCh)
		for {
			data, err := bybit.ReadMessage(conn)
			if err != nil {
				readErr = err
				return
			}
			if data == nil {
				continue
			}
			select {
			case msgCh <- data:
			case <-connCtx.Done():
				return
			}
		}
	}()

	go func() {
		if err := exchange.BybitSubscribeBatched(conn, args); err != nil {
			if connCtx.Err() == nil {
				slog.Error("bybit linear orderbook: subscribe failed", "error", err)
				conn.Close()
			}
			return
		}
		slog.Info("bybit linear orderbook: stream connected", "symbols", len(symbols))
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case change := <-m.changes:
			m.handleChange(change)
		case data, ok := <-msgCh:
			if !ok {
				return fmt.Errorf("connection closed: %w", readErr)
			}
			if delta := m.handleDepthMessage(data); delta.Symbol != "" && m.onBookDelta != nil {
				m.onBookDelta(delta)
			}
		}
	}
}

func (m *BybitLinearManager) Symbols() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]string, 0, len(m.books))
	for sym := range m.books {
		result = append(result, sym)
	}
	return result
}

func (m *BybitLinearManager) handleChange(change symbolsync.SymbolChange) {
	upper := strings.ToUpper(change.Symbol)
	arg := fmt.Sprintf("orderbook.1000.%s", upper)

	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()

	if change.Active {
		m.mu.Lock()
		m.books[upper] = &bybitLinearBook{
			bids: make(map[float64]float64),
			asks: make(map[float64]float64),
		}
		m.mu.Unlock()

		if conn != nil {
			if err := bybit.Subscribe(conn, []string{arg}); err != nil {
				slog.Error("bybit linear orderbook: subscribe failed", "symbol", upper, "error", err)
			} else {
				slog.Info("bybit linear orderbook: subscribed", "symbol", upper)
			}
		}
	} else {
		if conn != nil {
			if err := bybit.Unsubscribe(conn, []string{arg}); err != nil {
				slog.Error("bybit linear orderbook: unsubscribe failed", "symbol", upper, "error", err)
			} else {
				slog.Info("bybit linear orderbook: unsubscribed", "symbol", upper)
			}
		}
		m.mu.Lock()
		delete(m.books, upper)
		m.mu.Unlock()
	}
}

func (m *BybitLinearManager) WithBook(symbol string, fn func(BookView)) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	b, ok := m.books[symbol]
	if !ok || !b.synced {
		return false
	}

	view := BookView{
		Symbol:    symbol,
		BidLevels: b.bids,
		AskLevels: b.asks,
	}
	if b.bestBid.ok {
		view.BestBid = Level{Price: b.bestBid.price, Qty: b.bestBid.qty}
		view.HasBestBid = true
	}
	if b.bestAsk.ok {
		view.BestAsk = Level{Price: b.bestAsk.price, Qty: b.bestAsk.qty}
		view.HasBestAsk = true
	}

	fn(view)
	return true
}

func (m *BybitLinearManager) handleDepthMessage(data []byte) BookDelta {
	raw, err := decodeBybitDepth(data)
	if err != nil {
		slog.Warn("bybit linear depth: unmarshal failed", "error", err)
		return BookDelta{}
	}
	if raw.Topic == "" {
		return BookDelta{}
	}

	symbol := raw.Data.Symbol

	m.mu.Lock()
	defer m.mu.Unlock()

	b, ok := m.books[symbol]
	if !ok {
		return BookDelta{}
	}

	if raw.Data.UpdateID == 1 {
		b.synced = false
		b.bootstrap = false
		b.bids = make(map[float64]float64)
		b.asks = make(map[float64]float64)
		b.bestBid = bestLevel{}
		b.bestAsk = bestLevel{}
	}

	if raw.Type == "snapshot" {
		bids := parseDepthLevels(raw.Data.Bids)
		asks := parseDepthLevels(raw.Data.Asks)

		b.bids = make(map[float64]float64, len(bids))
		for _, l := range bids {
			if l.Qty > 0 {
				b.bids[l.Price] = l.Qty
			}
		}

		b.asks = make(map[float64]float64, len(asks))
		for _, l := range asks {
			if l.Qty > 0 {
				b.asks[l.Price] = l.Qty
			}
		}

		b.bestBid = findBestBid(b.bids)
		b.bestAsk = findBestAsk(b.asks)
		b.synced = true
		b.bootstrap = false
		return BookDelta{
			Symbol:         symbol,
			ExchangeTimeMs: raw.Timestamp,
			Bootstrap:      true,
		}
	}

	if raw.Type == "delta" && b.synced {
		bids := parseDepthLevels(raw.Data.Bids)
		asks := parseDepthLevels(raw.Data.Asks)

		for _, l := range bids {
			applyBidUpdate(b.bids, &b.bestBid, l.Price, l.Qty)
		}

		for _, l := range asks {
			applyAskUpdate(b.asks, &b.bestAsk, l.Price, l.Qty)
		}

		delta := BookDelta{
			Symbol:         symbol,
			ExchangeTimeMs: raw.Timestamp,
			Bids:           bids,
			Asks:           asks,
			Bootstrap:      b.bootstrap,
		}
		b.bootstrap = false
		return delta
	}

	return BookDelta{}
}
