package orderbook

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"
	"time"

	"warden/exchange-clients/binance"
	binanceFutures "warden/exchange-clients/binance/futures"
	"warden/exchange-clients/client"
	"warden/services/densities/internal/exchange"
	symbolsync "warden/services/densities/internal/sync"
)

type BinanceFuturesManager struct {
	bufferLimit    int
	snapshotRetry  time.Duration
	snapshotPacer  *exchange.Pacer
	wsURL          string
	depthLimit     int
	symbolsPerConn int
	api            *binanceFutures.API
	changes        <-chan symbolsync.SymbolChange
	onBookDelta    func(BookDelta)

	mu      sync.RWMutex
	conns   []*client.WSConn
	connMap map[string]int
	books   map[string]*futuresBook
}

type futuresBook struct {
	bids         map[float64]float64
	asks         map[float64]float64
	bestBid      bestLevel
	bestAsk      bestLevel
	lastUpdateID int64
	generation   uint64
	synced       bool
	loading      bool
	bootstrap    bool
	buffer       []futuresBufferedUpdate
}

type futuresBufferedUpdate struct {
	firstID int64
	finalID int64
	bids    []Level
	asks    []Level
}

func NewBinanceFuturesManager(wsURL string, depthLimit, symbolsPerConn int, api *binanceFutures.API, changes <-chan symbolsync.SymbolChange, onBookDelta func(BookDelta), bufferLimit int, snapshotRetry, snapshotInterval time.Duration) *BinanceFuturesManager {
	return &BinanceFuturesManager{
		bufferLimit:    bufferLimit,
		snapshotRetry:  snapshotRetry,
		snapshotPacer:  exchange.NewPacer(snapshotInterval),
		wsURL:          wsURL,
		depthLimit:     depthLimit,
		symbolsPerConn: symbolsPerConn,
		api:            api,
		changes:        changes,
		onBookDelta:    onBookDelta,
		connMap:        make(map[string]int),
		books:          make(map[string]*futuresBook),
	}
}

func (m *BinanceFuturesManager) Run(ctx context.Context, symbols []string) {
	uppers := make([]string, len(symbols))
	for i, sym := range symbols {
		uppers[i] = strings.ToUpper(sym)
	}
	groups := splitBatches(uppers, m.symbolsPerConn)

	m.mu.Lock()
	m.conns = make([]*client.WSConn, len(groups))
	for i, group := range groups {
		for _, sym := range group {
			m.books[sym] = &futuresBook{
				bids: make(map[float64]float64),
				asks: make(map[float64]float64),
			}
			m.connMap[sym] = i
		}
	}
	m.mu.Unlock()

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case change := <-m.changes:
				m.handleChange(ctx, change)
			}
		}
	}()

	var wg sync.WaitGroup
	for i := range groups {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			m.shardLoop(ctx, idx)
		}(i)
	}
	wg.Wait()
}

func (m *BinanceFuturesManager) shardLoop(ctx context.Context, idx int) {
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		start := time.Now()
		err := m.shardStream(ctx, idx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		slog.Error("binance futures orderbook: shard disconnected, reconnecting", "shard", idx, "error", err, "backoff", backoff)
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

func (m *BinanceFuturesManager) resetShard(idx int) (symbols []string, generations map[string]uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	generations = make(map[string]uint64)
	for sym, connIdx := range m.connMap {
		if connIdx != idx {
			continue
		}
		b, ok := m.books[sym]
		if !ok {
			continue
		}
		b.generation++
		b.bestBid = bestLevel{}
		b.bestAsk = bestLevel{}
		b.synced = false
		b.loading = false
		b.bootstrap = false
		b.buffer = nil
		b.lastUpdateID = 0
		symbols = append(symbols, sym)
		generations[sym] = b.generation
	}
	return symbols, generations
}

func (m *BinanceFuturesManager) shardStream(ctx context.Context, idx int) error {
	connCtx, connCancel := context.WithCancel(ctx)
	defer connCancel()

	symbols, generations := m.resetShard(idx)

	conn, err := client.DialWS(ctx, m.wsURL)
	if err != nil {
		return fmt.Errorf("ws connect: %w", err)
	}
	defer conn.Close()

	if len(symbols) > 0 {
		params := make([]string, len(symbols))
		for j, s := range symbols {
			params[j] = fmt.Sprintf("%s@depth@500ms", strings.ToLower(s))
		}
		if err := exchange.SubscribeBatched(conn, params); err != nil {
			return fmt.Errorf("subscribe: %w", err)
		}
	}

	m.mu.Lock()
	m.conns[idx] = conn
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		if m.conns[idx] == conn {
			m.conns[idx] = nil
		}
		m.mu.Unlock()
	}()

	slog.Info("binance futures orderbook: shard connected", "shard", idx, "symbols", len(symbols))

	go m.loadAllSnapshots(connCtx, idx, symbols, generations)

	msgCh := make(chan []byte, client.StreamBuffer)
	errCh := make(chan error, 1)
	go func() {
		for {
			data, err := binance.ReadMessage(conn)
			if err != nil {
				errCh <- err
				return
			}
			select {
			case msgCh <- data:
			case <-connCtx.Done():
				return
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-errCh:
			return fmt.Errorf("connection closed: %w", err)
		case data := <-msgCh:
			if delta := m.handleDepthUpdate(data); delta.Symbol != "" && m.onBookDelta != nil {
				m.onBookDelta(delta)
			}
		}
	}
}

func (m *BinanceFuturesManager) loadAllSnapshots(ctx context.Context, idx int, symbols []string, generations map[string]uint64) {
	pending := symbols
	for attempt := 0; len(pending) > 0; attempt++ {
		if attempt > 0 {
			slog.Warn("binance futures orderbook: retrying failed snapshots", "shard", idx, "count", len(pending), "attempt", attempt)
			select {
			case <-time.After(m.snapshotRetry):
			case <-ctx.Done():
				return
			}
		}
		var failed []string
		for _, sym := range pending {
			if !m.snapshotPacer.Wait(ctx) {
				return
			}
			generation := generations[sym]
			m.mu.Lock()
			b, ok := m.books[sym]
			if ok && b.generation == generation {
				b.loading = true
			}
			m.mu.Unlock()
			if !ok {
				continue
			}
			if err := m.loadSnapshot(ctx, sym, generation); err != nil {
				if ctx.Err() != nil {
					return
				}
				slog.Error("binance futures orderbook: snapshot failed", "symbol", sym, "error", err)
				failed = append(failed, sym)
			}
		}
		pending = failed
	}
	slog.Info("binance futures orderbook: shard snapshots loaded", "shard", idx, "total", len(symbols))
}

func (m *BinanceFuturesManager) WithBook(symbol string, fn func(BookView)) bool {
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

func (m *BinanceFuturesManager) Symbols() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]string, 0, len(m.books))
	for sym := range m.books {
		result = append(result, sym)
	}
	return result
}

func (m *BinanceFuturesManager) handleChange(ctx context.Context, change symbolsync.SymbolChange) {
	upper := strings.ToUpper(change.Symbol)
	lower := strings.ToLower(change.Symbol)
	param := fmt.Sprintf("%s@depth@500ms", lower)

	if change.Active {
		m.mu.Lock()
		if _, exists := m.books[upper]; exists {
			m.mu.Unlock()
			return
		}
		connIdx := m.leastLoadedConn()
		m.books[upper] = &futuresBook{
			bids:    make(map[float64]float64),
			asks:    make(map[float64]float64),
			loading: true,
		}
		m.connMap[upper] = connIdx
		var conn *client.WSConn
		if connIdx < len(m.conns) {
			conn = m.conns[connIdx]
		}
		m.mu.Unlock()

		if conn == nil {
			return
		}
		if err := binance.Subscribe(conn, []string{param}); err != nil {
			slog.Error("binance futures orderbook: subscribe failed", "symbol", upper, "error", err)
			return
		}
		slog.Info("binance futures orderbook: subscribed", "symbol", upper)
		go func() {
			if !m.snapshotPacer.Wait(ctx) {
				return
			}
			if err := m.loadSnapshot(ctx, upper, 0); err != nil {
				slog.Error("binance futures orderbook: snapshot failed", "symbol", upper, "error", err)
			}
		}()
		return
	}

	m.mu.Lock()
	var conn *client.WSConn
	if idx, ok := m.connMap[upper]; ok && idx < len(m.conns) {
		conn = m.conns[idx]
	}
	delete(m.books, upper)
	delete(m.connMap, upper)
	m.mu.Unlock()
	if conn == nil {
		return
	}
	if err := binance.Unsubscribe(conn, []string{param}); err != nil {
		slog.Error("binance futures orderbook: unsubscribe failed", "symbol", upper, "error", err)
	} else {
		slog.Info("binance futures orderbook: unsubscribed", "symbol", upper)
	}
}

func (m *BinanceFuturesManager) loadSnapshot(ctx context.Context, symbol string, generation uint64) error {
	snap, err := m.api.FetchDepthSnapshot(ctx, symbol, m.depthLimit)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	b, ok := m.books[symbol]
	if !ok || b.generation != generation {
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

func (m *BinanceFuturesManager) handleDepthUpdate(data []byte) BookDelta {
	raw, err := decodeBinanceDepth(data)
	if err != nil {
		slog.Warn("binance futures depth: unmarshal failed", "error", err)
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
			b.buffer = append(b.buffer, futuresBufferedUpdate{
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

func (m *BinanceFuturesManager) leastLoadedConn() int {
	if len(m.conns) == 0 {
		return 0
	}
	counts := make([]int, len(m.conns))
	for _, idx := range m.connMap {
		if idx < len(counts) {
			counts[idx]++
		}
	}
	minIdx := 0
	for i, c := range counts {
		if c < counts[minIdx] {
			minIdx = i
		}
	}
	return minIdx
}

func splitBatches(symbols []string, batchSize int) [][]string {
	if batchSize <= 0 {
		return [][]string{symbols}
	}
	var batches [][]string
	for i := 0; i < len(symbols); i += batchSize {
		end := i + batchSize
		if end > len(symbols) {
			end = len(symbols)
		}
		batches = append(batches, symbols[i:end])
	}
	return batches
}
