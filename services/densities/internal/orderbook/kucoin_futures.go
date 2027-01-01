package orderbook

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"warden/exchange-clients/client"
	"warden/exchange-clients/kucoin"
	kucoinFutures "warden/exchange-clients/kucoin/futures"
	"warden/services/densities/internal/exchange"
	symbolsync "warden/services/densities/internal/sync"
)

type KucoinFuturesManager struct {
	bufferLimit   int
	snapshotRetry time.Duration
	api           *kucoinFutures.API
	multipliers   map[string]float64
	changes       <-chan symbolsync.KucoinFuturesChange
	onBookDelta   func(BookDelta)

	mu             sync.RWMutex
	ctx            context.Context
	shards         []int
	books          map[string]*kucoinFuturesBook
	conns          map[int]*client.WSConn
	subscribePacer *exchange.Pacer
	snapshotMu     sync.Mutex
	nextSnapshotAt time.Time
	tokenMu        sync.Mutex
	tokenReady     chan struct{}
	tokenErr       error
	token          *kucoin.PublicToken
}

type kucoinFuturesBook struct {
	mu             sync.RWMutex
	shard          int
	mult           float64
	bids           map[float64]float64
	asks           map[float64]float64
	bestBid        bestLevel
	bestAsk        bestLevel
	synced         bool
	loading        bool
	bootstrap      bool
	lastSequenceID int64
	buffer         []kucoinFuturesBuffered
}

type kucoinFuturesBuffered struct {
	sequence int64
	price    float64
	qty      float64
	side     string
}

func NewKucoinFuturesManager(api *kucoinFutures.API, multipliers map[string]float64, changes <-chan symbolsync.KucoinFuturesChange, onBookDelta func(BookDelta), bufferLimit int, snapshotRetry time.Duration) *KucoinFuturesManager {
	return &KucoinFuturesManager{
		bufferLimit:    bufferLimit,
		snapshotRetry:  snapshotRetry,
		api:            api,
		multipliers:    multipliers,
		changes:        changes,
		onBookDelta:    onBookDelta,
		books:          make(map[string]*kucoinFuturesBook),
		conns:          make(map[int]*client.WSConn),
		subscribePacer: exchange.NewPacer(kucoinSubscribeInterval),
	}
}

func (m *KucoinFuturesManager) getToken(ctx context.Context) (*kucoin.PublicToken, error) {
	m.tokenMu.Lock()
	if m.token != nil {
		token := m.token
		m.tokenMu.Unlock()
		return token, nil
	}
	if m.tokenReady != nil {
		ready := m.tokenReady
		m.tokenMu.Unlock()
		select {
		case <-ready:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		m.tokenMu.Lock()
		token, err := m.token, m.tokenErr
		m.tokenMu.Unlock()
		if token == nil {
			if err == nil {
				err = fmt.Errorf("kucoin public token unavailable")
			}
			return nil, err
		}
		return token, nil
	}
	ready := make(chan struct{})
	m.tokenReady = ready
	m.tokenMu.Unlock()

	token, err := m.api.GetPublicToken(ctx)

	m.tokenMu.Lock()
	m.token, m.tokenErr, m.tokenReady = token, err, nil
	m.tokenMu.Unlock()
	close(ready)

	if err != nil {
		return nil, err
	}
	return token, nil
}

func (m *KucoinFuturesManager) invalidateToken() {
	m.tokenMu.Lock()
	m.token = nil
	m.tokenMu.Unlock()
}

func (m *KucoinFuturesManager) Run(ctx context.Context, symbols []string) {
	uppers := make([]string, len(symbols))
	for i, sym := range symbols {
		uppers[i] = strings.ToUpper(sym)
	}

	m.mu.Lock()
	for i, sym := range uppers {
		shard := i / kucoinSymbolsPerConn
		if shard == len(m.shards) {
			m.shards = append(m.shards, 0)
		}
		m.shards[shard]++
		m.books[sym] = m.newBook(shard, sym)
	}
	chunks := len(m.shards)
	m.ctx = ctx
	m.mu.Unlock()

	slog.Info("kucoin futures orderbook: splitting connections", "symbols", len(uppers), "connections", chunks)

	var wg sync.WaitGroup
	for i := 0; i < chunks; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			m.shardLoop(ctx, idx)
		}(i)
	}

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

	wg.Wait()
}

func (m *KucoinFuturesManager) multiplierFor(symbol string) float64 {
	mult := m.multipliers[symbol]
	if mult <= 0 {
		return 1
	}
	return mult
}

func (m *KucoinFuturesManager) newBook(shard int, symbol string) *kucoinFuturesBook {
	return &kucoinFuturesBook{
		shard:   shard,
		mult:    m.multiplierFor(symbol),
		bids:    make(map[float64]float64),
		asks:    make(map[float64]float64),
		loading: true,
	}
}

func (m *KucoinFuturesManager) leastLoadedShard() (int, bool) {
	for i, n := range m.shards {
		if n < kucoinSymbolsPerConn {
			return i, false
		}
	}
	m.shards = append(m.shards, 0)
	return len(m.shards) - 1, true
}

func (m *KucoinFuturesManager) shardSymbols(idx int) []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	symbols := make([]string, 0, kucoinSymbolsPerConn)
	for sym, b := range m.books {
		if b.shard == idx {
			symbols = append(symbols, sym)
		}
	}
	return symbols
}

func (m *KucoinFuturesManager) handleChange(ctx context.Context, change symbolsync.KucoinFuturesChange) {
	upper := strings.ToUpper(change.Symbol)
	topic := "/contractMarket/level2:" + upper

	if change.Active {
		m.mu.Lock()
		if change.Multiplier > 0 {
			m.multipliers[upper] = change.Multiplier
		}
		if b, exists := m.books[upper]; exists {
			m.mu.Unlock()
			if change.Multiplier > 0 {
				b.mu.Lock()
				b.mult = change.Multiplier
				b.mu.Unlock()
			}
			return
		}
		shard, startShard := m.leastLoadedShard()
		m.shards[shard]++
		m.books[upper] = m.newBook(shard, upper)
		conn := m.conns[shard]
		m.mu.Unlock()

		if startShard {
			go m.shardLoop(ctx, shard)
		}

		if !startShard && conn != nil && m.subscribePacer.Wait(ctx) {
			if err := kucoin.Subscribe(conn, topic); err != nil {
				slog.Error("kucoin futures orderbook: subscribe failed", "symbol", upper, "error", err)
			} else {
				slog.Info("kucoin futures orderbook: subscribed", "symbol", upper)
			}
		}

		go func() {
			if !m.waitSnapshotSlot(ctx) {
				return
			}
			err := m.loadSnapshot(ctx, upper)
			if err != nil {
				slog.Error("kucoin futures orderbook: snapshot failed", "symbol", upper, "error", err)
			}
		}()
	} else {
		m.mu.Lock()
		if b, exists := m.books[upper]; exists {
			delete(m.books, upper)
			m.shards[b.shard]--
		}
		conns := m.allConns()
		m.mu.Unlock()

		for _, conn := range conns {
			kucoin.Unsubscribe(conn, topic)
		}
		slog.Info("kucoin futures orderbook: unsubscribed", "symbol", upper)
	}
}

func (m *KucoinFuturesManager) anyConn() *client.WSConn {
	for _, c := range m.conns {
		if c != nil {
			return c
		}
	}
	return nil
}

func (m *KucoinFuturesManager) allConns() []*client.WSConn {
	var result []*client.WSConn
	for _, c := range m.conns {
		if c != nil {
			result = append(result, c)
		}
	}
	return result
}

func (m *KucoinFuturesManager) shardLoop(ctx context.Context, idx int) {
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}

		symbols := m.shardSymbols(idx)

		m.mu.RLock()
		resetBooks := make([]*kucoinFuturesBook, 0, len(symbols))
		for _, sym := range symbols {
			if b, ok := m.books[sym]; ok {
				resetBooks = append(resetBooks, b)
			}
		}
		m.mu.RUnlock()
		for _, b := range resetBooks {
			b.mu.Lock()
			b.bestBid = bestLevel{}
			b.bestAsk = bestLevel{}
			b.synced = false
			b.loading = false
			b.bootstrap = false
			b.buffer = nil
			b.lastSequenceID = 0
			b.mu.Unlock()
		}

		start := time.Now()
		err := m.shardStream(ctx, idx, symbols)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		slog.Error("kucoin futures orderbook: shard disconnected, reconnecting", "shard", idx, "error", err, "backoff", backoff)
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

func (m *KucoinFuturesManager) shardStream(ctx context.Context, idx int, symbols []string) error {
	connCtx, connCancel := context.WithCancel(ctx)
	defer connCancel()

	pt, err := m.getToken(ctx)
	if err != nil {
		return fmt.Errorf("get token: %w", err)
	}

	m.mu.RLock()
	activeSymbols := make([]string, 0, len(symbols))
	for _, s := range symbols {
		if _, ok := m.books[s]; ok {
			activeSymbols = append(activeSymbols, s)
		}
	}
	topics := kucoinTopics("/contractMarket/level2:", activeSymbols)
	m.mu.RUnlock()

	if len(topics) == 0 {
		return fmt.Errorf("shard %d has no active symbols", idx)
	}

	conn, err := kucoin.DialAndSubscribe(connCtx, pt.Endpoint, pt.Token, nil)
	if err != nil {
		m.invalidateToken()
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

	go func() {
		if err := exchange.KucoinSubscribePaced(connCtx, conn, topics, m.subscribePacer); err != nil {
			if connCtx.Err() == nil {
				slog.Error("kucoin futures orderbook: subscribe failed", "shard", idx, "error", err)
				conn.Close()
			}
			return
		}
		slog.Info("kucoin futures orderbook: shard connected", "shard", idx, "symbols", len(activeSymbols))
		m.loadAllSnapshots(connCtx, activeSymbols)
	}()

	for {
		data, err := kucoin.ReadMessage(conn)
		if err != nil {
			return err
		}
		if data == nil {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if delta := m.handleDepthUpdate(data); delta.Symbol != "" && m.onBookDelta != nil {
			m.onBookDelta(delta)
		}
	}
}

func (m *KucoinFuturesManager) loadAllSnapshots(ctx context.Context, symbols []string) {
	pending := symbols
	for attempt := 0; len(pending) > 0; attempt++ {
		if attempt > 0 {
			slog.Warn("kucoin futures orderbook: retrying failed snapshots", "count", len(pending), "attempt", attempt)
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
			m.setLoading(sym, true)
			if !m.waitSnapshotSlot(ctx) {
				return
			}
			err := m.loadSnapshot(ctx, sym)
			if err != nil {
				m.setLoading(sym, false)
				slog.Error("kucoin futures orderbook: snapshot failed", "symbol", sym, "error", err)
				failed = append(failed, sym)
			}
			if i > 0 && i%100 == 0 {
				slog.Info("kucoin futures orderbook: loading snapshots", "progress", fmt.Sprintf("%d/%d", i, len(pending)))
			}
		}
		pending = failed
	}
	slog.Info("kucoin futures orderbook: all snapshots loaded", "total", len(symbols))
}

func (m *KucoinFuturesManager) setLoading(symbol string, loading bool) {
	m.mu.RLock()
	b, ok := m.books[symbol]
	m.mu.RUnlock()
	if !ok {
		return
	}
	b.mu.Lock()
	if !b.synced {
		b.loading = loading
		b.buffer = nil
	}
	b.mu.Unlock()
}

func (m *KucoinFuturesManager) loadSnapshot(ctx context.Context, symbol string) error {
	snap, err := m.api.FetchDepthSnapshot(ctx, symbol)
	if err != nil {
		return err
	}

	m.mu.RLock()
	b, ok := m.books[symbol]
	m.mu.RUnlock()
	if !ok {
		return nil
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	mult := b.mult

	b.bids = make(map[float64]float64, len(snap.Bids))
	for _, l := range snap.Bids {
		qty := l.Qty * mult
		if qty > 0 {
			b.bids[l.Price] = qty
		}
	}

	b.asks = make(map[float64]float64, len(snap.Asks))
	for _, l := range snap.Asks {
		qty := l.Qty * mult
		if qty > 0 {
			b.asks[l.Price] = qty
		}
	}

	b.lastSequenceID = snap.Sequence

	for _, upd := range b.buffer {
		if upd.sequence <= snap.Sequence {
			continue
		}
		qty := upd.qty * mult
		if upd.side == "buy" {
			applyBidUpdate(b.bids, &b.bestBid, upd.price, qty)
		} else {
			applyAskUpdate(b.asks, &b.bestAsk, upd.price, qty)
		}
		b.lastSequenceID = upd.sequence
	}

	b.bestBid = findBestBid(b.bids)
	b.bestAsk = findBestAsk(b.asks)
	b.buffer = nil
	b.loading = false
	b.synced = true
	b.bootstrap = true
	return nil
}

func (m *KucoinFuturesManager) WithBook(symbol string, fn func(BookView)) bool {
	m.mu.RLock()
	b, ok := m.books[symbol]
	m.mu.RUnlock()
	if !ok {
		return false
	}

	b.mu.RLock()
	defer b.mu.RUnlock()

	if !b.synced {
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

func (m *KucoinFuturesManager) handleDepthUpdate(data []byte) BookDelta {
	raw, err := decodeKucoinFuturesDepth(data)
	if err != nil {
		slog.Warn("kucoin futures depth: unmarshal failed", "error", err)
		return BookDelta{}
	}

	priceText, rest, ok := strings.Cut(raw.Data.Change, ",")
	if !ok {
		return BookDelta{}
	}
	side, qtyText, ok := strings.Cut(rest, ",")
	if !ok {
		return BookDelta{}
	}

	price, err := strconv.ParseFloat(priceText, 64)
	if err != nil {
		return BookDelta{}
	}
	qty, err := strconv.ParseFloat(qtyText, 64)
	if err != nil {
		return BookDelta{}
	}

	symbol := kucoinParseSymbolFromTopic(raw.Topic)

	m.mu.RLock()
	b, ok := m.books[symbol]
	m.mu.RUnlock()
	if !ok {
		return BookDelta{}
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if !b.synced {
		if b.loading {
			if len(b.buffer) >= m.bufferLimit {
				b.buffer = b.buffer[:0]
				slog.Warn("orderbook buffer overflow while loading snapshot, dropping buffered updates", "symbol", symbol, "limit", m.bufferLimit)
			}
			b.buffer = append(b.buffer, kucoinFuturesBuffered{
				sequence: raw.Data.Sequence,
				price:    price,
				qty:      qty,
				side:     side,
			})
		}
		return BookDelta{}
	}

	if raw.Data.Sequence <= b.lastSequenceID {
		return BookDelta{}
	}

	adjustedQty := qty * b.mult

	var delta BookDelta
	if side == "buy" {
		applyBidUpdate(b.bids, &b.bestBid, price, adjustedQty)
		delta.Bids = []Level{{Price: price, Qty: adjustedQty}}
	} else {
		applyAskUpdate(b.asks, &b.bestAsk, price, adjustedQty)
		delta.Asks = []Level{{Price: price, Qty: adjustedQty}}
	}

	b.lastSequenceID = raw.Data.Sequence
	delta.Symbol = symbol
	delta.ExchangeTimeMs = raw.Data.Timestamp
	delta.Bootstrap = b.bootstrap
	b.bootstrap = false
	return delta
}

func kucoinParseSymbolFromTopic(topic string) string {
	if idx := strings.LastIndex(topic, ":"); idx >= 0 {
		return topic[idx+1:]
	}
	return topic
}

type kucoinFuturesDepthMsg struct {
	Topic string                 `json:"topic"`
	Data  kucoinFuturesDepthData `json:"data"`
}

type kucoinFuturesDepthData struct {
	Sequence  int64  `json:"sequence"`
	Change    string `json:"change"`
	Timestamp int64  `json:"timestamp"`
}

const kucoinFuturesSnapshotInterval = 150 * time.Millisecond

func (m *KucoinFuturesManager) waitSnapshotSlot(ctx context.Context) bool {
	m.snapshotMu.Lock()
	now := time.Now()
	if m.nextSnapshotAt.Before(now) {
		m.nextSnapshotAt = now
	}
	slot := m.nextSnapshotAt
	m.nextSnapshotAt = slot.Add(kucoinFuturesSnapshotInterval)
	m.snapshotMu.Unlock()

	delay := time.Until(slot)
	if delay <= 0 {
		return true
	}
	select {
	case <-time.After(delay):
		return true
	case <-ctx.Done():
		return false
	}
}
