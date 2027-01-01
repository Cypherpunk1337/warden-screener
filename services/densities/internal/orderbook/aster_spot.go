package orderbook

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"
	"time"

	"warden/exchange-clients/aster"
	asterSpot "warden/exchange-clients/aster/spot"
	"warden/exchange-clients/client"
	"warden/services/densities/internal/exchange"
	symbolsync "warden/services/densities/internal/sync"
)

type AsterSpotManager struct {
	bufferLimit   int
	snapshotRetry time.Duration
	snapshotPacer *exchange.Pacer
	wsURL         string
	depthLimit    int
	api           *asterSpot.API
	changes       <-chan symbolsync.SymbolChange
	onBookDelta   func(BookDelta)

	mu         sync.RWMutex
	conn       *client.WSConn
	books      map[string]*asterSpotBook
	generation uint64
}

type asterSpotBook struct {
	bids         map[float64]float64
	asks         map[float64]float64
	bestBid      bestLevel
	bestAsk      bestLevel
	lastUpdateID int64
	synced       bool
	loading      bool
	bootstrap    bool
	buffer       []asterSpotBufferedUpdate
}

type asterSpotBufferedUpdate struct {
	firstID int64
	finalID int64
	bids    []Level
	asks    []Level
}

func NewAsterSpotManager(wsURL string, depthLimit int, api *asterSpot.API, changes <-chan symbolsync.SymbolChange, onBookDelta func(BookDelta), bufferLimit int, snapshotRetry, snapshotInterval time.Duration) *AsterSpotManager {
	return &AsterSpotManager{
		bufferLimit:   bufferLimit,
		snapshotRetry: snapshotRetry,
		snapshotPacer: exchange.NewPacer(snapshotInterval),
		wsURL:         wsURL,
		depthLimit:    depthLimit,
		api:           api,
		changes:       changes,
		onBookDelta:   onBookDelta,
		books:         make(map[string]*asterSpotBook),
	}
}

func (m *AsterSpotManager) Run(ctx context.Context, symbols []string) {
	for _, sym := range symbols {
		upper := strings.ToUpper(sym)
		m.mu.Lock()
		m.books[upper] = &asterSpotBook{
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
		slog.Error("aster spot orderbook: stream disconnected, reconnecting", "error", err, "backoff", backoff)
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

func (m *AsterSpotManager) connectAndStream(ctx context.Context) error {
	connCtx, connCancel := context.WithCancel(ctx)
	defer connCancel()

	m.mu.Lock()
	m.generation++
	gen := m.generation
	symbols := make([]string, 0, len(m.books))
	for sym, b := range m.books {
		symbols = append(symbols, sym)
		b.bestBid = bestLevel{}
		b.bestAsk = bestLevel{}
		b.synced = false
		b.loading = false
		b.bootstrap = false
		b.buffer = nil
		b.lastUpdateID = 0
	}
	m.mu.Unlock()

	params := make([]string, len(symbols))
	for i, s := range symbols {
		params[i] = fmt.Sprintf("%s@depth@100ms", strings.ToLower(s))
	}

	conn, err := client.DialWS(ctx, m.wsURL)
	if err != nil {
		return fmt.Errorf("ws connect: %w", err)
	}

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
			data, err := aster.ReadMessage(conn)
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
		if err := exchange.AsterSubscribeBatched(conn, params); err != nil {
			if connCtx.Err() == nil {
				slog.Error("aster spot orderbook: subscribe failed", "error", err)
				conn.Close()
			}
			return
		}
		slog.Info("aster spot orderbook: stream connected", "symbols", len(symbols))
		m.loadAllSnapshots(connCtx, symbols, gen)
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case change := <-m.changes:
			m.handleChange(connCtx, change)
		case data, ok := <-msgCh:
			if !ok {
				return fmt.Errorf("connection closed: %w", readErr)
			}
			if delta := m.handleDepthUpdate(data); delta.Symbol != "" && m.onBookDelta != nil {
				m.onBookDelta(delta)
			}
		}
	}
}

func (m *AsterSpotManager) loadAllSnapshots(ctx context.Context, symbols []string, generation uint64) {
	pending := symbols
	for attempt := 0; len(pending) > 0; attempt++ {
		if attempt > 0 {
			slog.Warn("aster spot orderbook: retrying failed snapshots", "count", len(pending), "attempt", attempt)
			select {
			case <-time.After(m.snapshotRetry):
			case <-ctx.Done():
				return
			}
		}
		var failed []string
		for i, sym := range pending {
			if ctx.Err() != nil {
				return
			}

			m.mu.Lock()
			b, ok := m.books[sym]
			if ok {
				b.loading = true
			}
			m.mu.Unlock()

			if ok {
				if err := m.loadSnapshot(ctx, sym, generation); err != nil {
					slog.Error("aster spot orderbook: snapshot failed", "symbol", sym, "error", err)
					failed = append(failed, sym)
				}
			}

			if i > 0 && i%100 == 0 {
				slog.Info("aster spot orderbook: loading snapshots", "progress", fmt.Sprintf("%d/%d", i, len(pending)))
			}
			if !m.snapshotPacer.Wait(ctx) {
				return
			}
		}
		pending = failed
	}
	slog.Info("aster spot orderbook: all snapshots loaded", "total", len(symbols))
}

func (m *AsterSpotManager) WithBook(symbol string, fn func(BookView)) bool {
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

func (m *AsterSpotManager) Symbols() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]string, 0, len(m.books))
	for sym := range m.books {
		result = append(result, sym)
	}
	return result
}

func (m *AsterSpotManager) handleChange(ctx context.Context, change symbolsync.SymbolChange) {
	upper := strings.ToUpper(change.Symbol)
	lower := strings.ToLower(change.Symbol)
	param := fmt.Sprintf("%s@depth@100ms", lower)

	m.mu.Lock()
	conn := m.conn
	gen := m.generation
	m.mu.Unlock()

	if change.Active {
		m.mu.Lock()
		m.books[upper] = &asterSpotBook{
			bids:    make(map[float64]float64),
			asks:    make(map[float64]float64),
			loading: true,
		}
		m.mu.Unlock()

		if conn != nil {
			if err := aster.Subscribe(conn, []string{param}); err != nil {
				slog.Error("aster spot orderbook: subscribe failed", "symbol", upper, "error", err)
			} else {
				slog.Info("aster spot orderbook: subscribed", "symbol", upper)
			}
		}

		go func() {
			if err := m.loadSnapshot(ctx, upper, gen); err != nil {
				slog.Error("aster spot orderbook: snapshot failed", "symbol", upper, "error", err)
			}
		}()
	} else {
		if conn != nil {
			if err := aster.Unsubscribe(conn, []string{param}); err != nil {
				slog.Error("aster spot orderbook: unsubscribe failed", "symbol", upper, "error", err)
			} else {
				slog.Info("aster spot orderbook: unsubscribed", "symbol", upper)
			}
		}
		m.mu.Lock()
		delete(m.books, upper)
		m.mu.Unlock()
	}
}

func (m *AsterSpotManager) loadSnapshot(ctx context.Context, symbol string, generation uint64) error {
	snap, err := m.api.FetchDepthSnapshot(ctx, symbol, m.depthLimit)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.generation != generation {
		return nil
	}

	b, ok := m.books[symbol]
	if !ok {
		return nil
	}

	snapBids := make(map[float64]float64, len(snap.Bids))
	minBidPrice := math.MaxFloat64
	for _, l := range snap.Bids {
		if l.Qty > 0 {
			snapBids[l.Price] = l.Qty
			if l.Price < minBidPrice {
				minBidPrice = l.Price
			}
		}
	}

	if len(snapBids) > 0 {
		for price := range b.bids {
			if price >= minBidPrice {
				delete(b.bids, price)
			}
		}
		for price, qty := range snapBids {
			b.bids[price] = qty
		}
	}

	snapAsks := make(map[float64]float64, len(snap.Asks))
	var maxAskPrice float64
	for _, l := range snap.Asks {
		if l.Qty > 0 {
			snapAsks[l.Price] = l.Qty
			if l.Price > maxAskPrice {
				maxAskPrice = l.Price
			}
		}
	}

	if len(snapAsks) > 0 {
		for price := range b.asks {
			if price <= maxAskPrice {
				delete(b.asks, price)
			}
		}
		for price, qty := range snapAsks {
			b.asks[price] = qty
		}
	}

	b.lastUpdateID = snap.LastUpdateID

	for _, upd := range b.buffer {
		if upd.finalID <= b.lastUpdateID {
			continue
		}
		for _, l := range upd.bids {
			if l.Qty == 0 {
				delete(b.bids, l.Price)
			} else {
				b.bids[l.Price] = l.Qty
			}
		}
		for _, l := range upd.asks {
			if l.Qty == 0 {
				delete(b.asks, l.Price)
			} else {
				b.asks[l.Price] = l.Qty
			}
		}
		b.lastUpdateID = upd.finalID
	}

	b.bestBid = findBestBid(b.bids)
	b.bestAsk = findBestAsk(b.asks)
	b.buffer = nil
	b.loading = false
	b.synced = true
	b.bootstrap = true
	return nil
}

func (m *AsterSpotManager) handleDepthUpdate(data []byte) BookDelta {
	raw, err := decodeBinanceDepth(data)
	if err != nil {
		slog.Warn("aster spot depth: unmarshal failed", "error", err)
		return BookDelta{}
	}
	if raw.Event != "depthUpdate" {
		return BookDelta{}
	}

	bids := parseDepthLevels(raw.Bids)
	asks := parseDepthLevels(raw.Asks)

	m.mu.Lock()
	defer m.mu.Unlock()

	b, ok := m.books[raw.Symbol]
	if !ok {
		return BookDelta{}
	}

	if !b.synced {
		if b.loading {
			if len(b.buffer) >= m.bufferLimit {
				b.buffer = b.buffer[:0]
				slog.Warn("orderbook buffer overflow while loading snapshot, dropping buffered updates", "symbol", raw.Symbol, "limit", m.bufferLimit)
			}
			b.buffer = append(b.buffer, asterSpotBufferedUpdate{
				firstID: raw.FirstID,
				finalID: raw.FinalID,
				bids:    bids,
				asks:    asks,
			})
		}
		return BookDelta{}
	}

	if raw.FinalID <= b.lastUpdateID {
		return BookDelta{}
	}

	for _, l := range bids {
		applyBidUpdate(b.bids, &b.bestBid, l.Price, l.Qty)
	}

	for _, l := range asks {
		applyAskUpdate(b.asks, &b.bestAsk, l.Price, l.Qty)
	}

	b.lastUpdateID = raw.FinalID
	delta := BookDelta{
		Symbol:         raw.Symbol,
		ExchangeTimeMs: raw.EventTime,
		Bids:           bids,
		Asks:           asks,
		Bootstrap:      b.bootstrap,
	}
	b.bootstrap = false
	return delta
}
