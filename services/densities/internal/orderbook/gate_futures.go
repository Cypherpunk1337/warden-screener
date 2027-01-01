package orderbook

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"warden/exchange-clients/client"
	"warden/exchange-clients/gate"
	"warden/services/densities/internal/exchange"
	symbolsync "warden/services/densities/internal/sync"
)

type GateFuturesManager struct {
	wsURL       string
	depthLevel  int
	multipliers map[string]float64
	changes     <-chan symbolsync.GateFuturesChange
	onBookDelta func(BookDelta)

	mu    sync.RWMutex
	books map[string]*gateFuturesBook
	conns map[int]*client.WSConn
}

type gateFuturesBook struct {
	bids         map[float64]float64
	asks         map[float64]float64
	bestBid      bestLevel
	bestAsk      bestLevel
	synced       bool
	lastUpdateID int64
}

func NewGateFuturesManager(wsURL string, depthLevel int, multipliers map[string]float64, changes <-chan symbolsync.GateFuturesChange, onBookDelta func(BookDelta)) *GateFuturesManager {
	return &GateFuturesManager{
		wsURL:       wsURL,
		depthLevel:  depthLevel,
		multipliers: multipliers,
		changes:     changes,
		onBookDelta: onBookDelta,
		books:       make(map[string]*gateFuturesBook),
		conns:       make(map[int]*client.WSConn),
	}
}

func (m *GateFuturesManager) Run(ctx context.Context, symbols []string) {
	uppers := make([]string, len(symbols))
	for i, sym := range symbols {
		uppers[i] = strings.ToUpper(sym)
	}

	m.mu.Lock()
	for _, sym := range uppers {
		m.books[sym] = &gateFuturesBook{
			bids: make(map[float64]float64),
			asks: make(map[float64]float64),
		}
	}
	m.mu.Unlock()

	chunks := splitSymbols(uppers, gateSymbolsPerConn)
	slog.Info("gate futures orderbook: splitting connections", "symbols", len(uppers), "connections", len(chunks))

	var wg sync.WaitGroup
	for i, chunk := range chunks {
		wg.Add(1)
		go func(idx int, syms []string) {
			defer wg.Done()
			m.shardLoop(ctx, idx, syms)
		}(i, chunk)
	}

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case change := <-m.changes:
				m.handleChange(change)
			}
		}
	}()

	wg.Wait()
}

func (m *GateFuturesManager) handleChange(change symbolsync.GateFuturesChange) {
	upper := strings.ToUpper(change.Symbol)
	topic := fmt.Sprintf("ob.%s.%d", upper, m.depthLevel)

	if change.Active {
		m.mu.Lock()
		if change.QuantoMultiplier > 0 {
			m.multipliers[upper] = change.QuantoMultiplier
		}
		m.books[upper] = &gateFuturesBook{
			bids: make(map[float64]float64),
			asks: make(map[float64]float64),
		}
		conn := m.anyConn()
		m.mu.Unlock()

		if conn != nil {
			if err := gate.Subscribe(conn, "futures.obu", []string{topic}); err != nil {
				slog.Error("gate futures orderbook: subscribe failed", "symbol", upper, "error", err)
			} else {
				slog.Info("gate futures orderbook: subscribed", "symbol", upper)
			}
		}
	} else {
		m.mu.Lock()
		delete(m.books, upper)
		conns := m.allConns()
		m.mu.Unlock()

		for _, conn := range conns {
			gate.Unsubscribe(conn, "futures.obu", []string{topic})
		}
		slog.Info("gate futures orderbook: unsubscribed", "symbol", upper)
	}
}

func (m *GateFuturesManager) anyConn() *client.WSConn {
	for _, c := range m.conns {
		if c != nil {
			return c
		}
	}
	return nil
}

func (m *GateFuturesManager) allConns() []*client.WSConn {
	var result []*client.WSConn
	for _, c := range m.conns {
		if c != nil {
			result = append(result, c)
		}
	}
	return result
}

func (m *GateFuturesManager) shardLoop(ctx context.Context, idx int, symbols []string) {
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}

		m.mu.Lock()
		for _, sym := range symbols {
			if b, ok := m.books[sym]; ok {
				b.bestBid = bestLevel{}
				b.bestAsk = bestLevel{}
				b.synced = false
			}
		}
		m.mu.Unlock()

		start := time.Now()
		err := m.shardStream(ctx, idx, symbols)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		slog.Error("gate futures orderbook: shard disconnected, reconnecting", "shard", idx, "error", err, "backoff", backoff)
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

func (m *GateFuturesManager) shardStream(ctx context.Context, idx int, symbols []string) error {
	connCtx, connCancel := context.WithCancel(ctx)
	defer connCancel()

	m.mu.RLock()
	payload := make([]string, 0, len(symbols))
	for _, s := range symbols {
		if _, ok := m.books[s]; ok {
			payload = append(payload, fmt.Sprintf("ob.%s.%d", s, m.depthLevel))
		}
	}
	m.mu.RUnlock()

	if len(payload) == 0 {
		return fmt.Errorf("shard %d has no active symbols", idx)
	}

	conn, err := client.DialWS(ctx, m.wsURL)
	if err != nil {
		return fmt.Errorf("ws connect: %w", err)
	}

	m.mu.Lock()
	m.conns[idx] = conn
	m.mu.Unlock()

	defer func() {
		conn.Close()
		m.mu.Lock()
		m.conns[idx] = nil
		m.mu.Unlock()
	}()

	gate.StartHeartbeat(connCtx, conn, "futures")

	if err := exchange.GateSubscribeBatched(conn, "futures.obu", payload); err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}

	slog.Info("gate futures orderbook: shard connected", "shard", idx, "symbols", len(symbols))

	for {
		data, err := gate.ReadMessage(conn)
		if err != nil {
			return err
		}
		if data == nil {
			continue
		}

		if ctx.Err() != nil {
			return ctx.Err()
		}

		if delta := m.handleDepthMessage(data); delta.Symbol != "" && m.onBookDelta != nil {
			m.onBookDelta(delta)
		}
	}
}

func (m *GateFuturesManager) WithBook(symbol string, fn func(BookView)) bool {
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

func (m *GateFuturesManager) handleDepthMessage(data []byte) BookDelta {
	raw, err := decodeGateDepth(data)
	if err != nil {
		slog.Warn("gate futures depth: unmarshal failed", "error", err)
		return BookDelta{}
	}
	if raw.Result == nil {
		return BookDelta{}
	}

	symbol := parseGateOBUSymbol(raw.Result.S)

	m.mu.Lock()
	defer m.mu.Unlock()

	b, ok := m.books[symbol]
	if !ok {
		return BookDelta{}
	}

	mult := m.multipliers[symbol]
	if mult == 0 {
		mult = 1
	}

	if raw.Result.Full {
		bids := scaleGateLevels(parseDepthLevels(raw.Result.Bids), mult)
		asks := scaleGateLevels(parseDepthLevels(raw.Result.Asks), mult)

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
		b.lastUpdateID = raw.Result.LastUpdateID
		return BookDelta{
			Symbol:         symbol,
			ExchangeTimeMs: raw.Result.T,
			Bootstrap:      true,
		}
	}

	if b.synced {
		if raw.Result.FirstUpdateID != 0 && raw.Result.FirstUpdateID != b.lastUpdateID+1 {
			slog.Warn("gate futures depth: discontinuity detected, marking unsynced",
				"symbol", symbol,
				"expected", b.lastUpdateID+1,
				"got", raw.Result.FirstUpdateID)
			b.synced = false
			return BookDelta{}
		}

		bids := scaleGateLevels(parseDepthLevels(raw.Result.Bids), mult)
		asks := scaleGateLevels(parseDepthLevels(raw.Result.Asks), mult)

		for _, l := range bids {
			applyBidUpdate(b.bids, &b.bestBid, l.Price, l.Qty)
		}

		for _, l := range asks {
			applyAskUpdate(b.asks, &b.bestAsk, l.Price, l.Qty)
		}

		b.lastUpdateID = raw.Result.LastUpdateID
		return BookDelta{
			Symbol:         symbol,
			ExchangeTimeMs: raw.Result.T,
			Bids:           bids,
			Asks:           asks,
		}
	}

	return BookDelta{}
}

func scaleGateLevels(levels []Level, multiplier float64) []Level {
	if multiplier == 1 {
		return levels
	}

	scaled := make([]Level, len(levels))
	for i, level := range levels {
		scaled[i] = Level{Price: level.Price, Qty: level.Qty * multiplier}
	}
	return scaled
}
