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
	kucoinSpot "warden/exchange-clients/kucoin/spot"
	"warden/services/densities/internal/exchange"
	symbolsync "warden/services/densities/internal/sync"
)

const kucoinSymbolsPerConn = 100

const kucoinSymbolsPerTopic = 100

const kucoinSubscribeInterval = 50 * time.Millisecond

type KucoinSpotManager struct {
	bufferLimit   int
	snapshotRetry time.Duration
	api           *kucoinSpot.API
	changes       <-chan symbolsync.SymbolChange
	onBookDelta   func(BookDelta)

	mu             sync.RWMutex
	ctx            context.Context
	shards         []int
	books          map[string]*kucoinSpotBook
	conns          map[int]*client.WSConn
	subscribePacer *exchange.Pacer
	snapshotMu     sync.Mutex
	nextSnapshotAt time.Time
	tokenMu        sync.Mutex
	tokenReady     chan struct{}
	tokenErr       error
	token          *kucoin.PublicToken
}

type kucoinSpotBook struct {
	mu             sync.RWMutex
	shard          int
	bids           map[float64]float64
	asks           map[float64]float64
	bestBid        bestLevel
	bestAsk        bestLevel
	synced         bool
	loading        bool
	bootstrap      bool
	lastSequenceID int64
	buffer         []kucoinSpotBuffered
}

type kucoinSpotBuffered struct {
	sequenceStart int64
	sequenceEnd   int64
	bids          []Level
	asks          []Level
}

func NewKucoinSpotManager(api *kucoinSpot.API, changes <-chan symbolsync.SymbolChange, onBookDelta func(BookDelta), bufferLimit int, snapshotRetry time.Duration) *KucoinSpotManager {
	return &KucoinSpotManager{
		bufferLimit:    bufferLimit,
		snapshotRetry:  snapshotRetry,
		api:            api,
		changes:        changes,
		onBookDelta:    onBookDelta,
		books:          make(map[string]*kucoinSpotBook),
		conns:          make(map[int]*client.WSConn),
		subscribePacer: exchange.NewPacer(kucoinSubscribeInterval),
	}
}

func (m *KucoinSpotManager) getToken(ctx context.Context) (*kucoin.PublicToken, error) {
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

func (m *KucoinSpotManager) invalidateToken() {
	m.tokenMu.Lock()
	m.token = nil
	m.tokenMu.Unlock()
}

func (m *KucoinSpotManager) Run(ctx context.Context, symbols []string) {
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

	slog.Info("kucoin spot orderbook: splitting connections", "symbols", len(uppers), "connections", chunks)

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

func (m *KucoinSpotManager) newBook(shard int, symbol string) *kucoinSpotBook {
	return &kucoinSpotBook{
		shard:   shard,
		bids:    make(map[float64]float64),
		asks:    make(map[float64]float64),
		loading: true,
	}
}

func (m *KucoinSpotManager) leastLoadedShard() (int, bool) {
	for i, n := range m.shards {
		if n < kucoinSymbolsPerConn {
			return i, false
		}
	}
	m.shards = append(m.shards, 0)
	return len(m.shards) - 1, true
}

func (m *KucoinSpotManager) shardSymbols(idx int) []string {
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

func (m *KucoinSpotManager) handleChange(ctx context.Context, change symbolsync.SymbolChange) {
	upper := strings.ToUpper(change.Symbol)
	topic := "/market/level2:" + upper

	if change.Active {
		m.mu.Lock()
		if _, exists := m.books[upper]; exists {
			m.mu.Unlock()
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
				slog.Error("kucoin spot orderbook: subscribe failed", "symbol", upper, "error", err)
			} else {
				slog.Info("kucoin spot orderbook: subscribed", "symbol", upper)
			}
		}

		go func() {
			if !m.waitSnapshotSlot(ctx) {
				return
			}
			err := m.loadSnapshot(ctx, upper)
			if err != nil {
				slog.Error("kucoin spot orderbook: snapshot failed", "symbol", upper, "error", err)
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
		slog.Info("kucoin spot orderbook: unsubscribed", "symbol", upper)
	}
}

func (m *KucoinSpotManager) anyConn() *client.WSConn {
	for _, c := range m.conns {
		if c != nil {
			return c
		}
	}
	return nil
}

func (m *KucoinSpotManager) allConns() []*client.WSConn {
	var result []*client.WSConn
	for _, c := range m.conns {
		if c != nil {
			result = append(result, c)
		}
	}
	return result
}

func (m *KucoinSpotManager) shardLoop(ctx context.Context, idx int) {
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}

		symbols := m.shardSymbols(idx)

		m.mu.RLock()
		resetBooks := make([]*kucoinSpotBook, 0, len(symbols))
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
		slog.Error("kucoin spot orderbook: shard disconnected, reconnecting", "shard", idx, "error", err, "backoff", backoff)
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

func (m *KucoinSpotManager) shardStream(ctx context.Context, idx int, symbols []string) error {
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
	topics := kucoinTopics("/market/level2:", activeSymbols)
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
				slog.Error("kucoin spot orderbook: subscribe failed", "shard", idx, "error", err)
				conn.Close()
			}
			return
		}
		slog.Info("kucoin spot orderbook: shard connected", "shard", idx, "symbols", len(activeSymbols))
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

func (m *KucoinSpotManager) loadAllSnapshots(ctx context.Context, symbols []string) {
	pending := symbols
	for attempt := 0; len(pending) > 0; attempt++ {
		if attempt > 0 {
			slog.Warn("kucoin spot orderbook: retrying failed snapshots", "count", len(pending), "attempt", attempt)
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
				slog.Error("kucoin spot orderbook: snapshot failed", "symbol", sym, "error", err)
				failed = append(failed, sym)
			}
			if i > 0 && i%100 == 0 {
				slog.Info("kucoin spot orderbook: loading snapshots", "progress", fmt.Sprintf("%d/%d", i, len(pending)))
			}
		}
		pending = failed
	}
	slog.Info("kucoin spot orderbook: all snapshots loaded", "total", len(symbols))
}

func (m *KucoinSpotManager) setLoading(symbol string, loading bool) {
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

func (m *KucoinSpotManager) loadSnapshot(ctx context.Context, symbol string) error {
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

	b.bids = make(map[float64]float64, len(snap.Bids))
	for _, l := range snap.Bids {
		if l.Qty > 0 {
			b.bids[l.Price] = l.Qty
		}
	}

	b.asks = make(map[float64]float64, len(snap.Asks))
	for _, l := range snap.Asks {
		if l.Qty > 0 {
			b.asks[l.Price] = l.Qty
		}
	}

	b.lastSequenceID = snap.Sequence

	for _, upd := range b.buffer {
		if upd.sequenceEnd <= snap.Sequence {
			continue
		}
		for _, l := range upd.bids {
			applyBidUpdate(b.bids, &b.bestBid, l.Price, l.Qty)
		}
		for _, l := range upd.asks {
			applyAskUpdate(b.asks, &b.bestAsk, l.Price, l.Qty)
		}
		b.lastSequenceID = upd.sequenceEnd
	}

	b.bestBid = findBestBid(b.bids)
	b.bestAsk = findBestAsk(b.asks)
	b.buffer = nil
	b.loading = false
	b.synced = true
	b.bootstrap = true
	return nil
}

func (m *KucoinSpotManager) WithBook(symbol string, fn func(BookView)) bool {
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

func (m *KucoinSpotManager) handleDepthUpdate(data []byte) BookDelta {
	raw, err := decodeKucoinSpotDepth(data)
	if err != nil {
		slog.Warn("kucoin spot depth: unmarshal failed", "error", err)
		return BookDelta{}
	}

	symbol := raw.Data.Symbol

	m.mu.RLock()
	b, ok := m.books[symbol]
	m.mu.RUnlock()
	if !ok {
		return BookDelta{}
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	bids := kucoinParseChangeLevels(raw.Data.Changes.Bids)
	asks := kucoinParseChangeLevels(raw.Data.Changes.Asks)

	if !b.synced {
		if b.loading {
			if len(b.buffer) >= m.bufferLimit {
				b.buffer = b.buffer[:0]
				slog.Warn("orderbook buffer overflow while loading snapshot, dropping buffered updates", "symbol", symbol, "limit", m.bufferLimit)
			}
			b.buffer = append(b.buffer, kucoinSpotBuffered{
				sequenceStart: raw.Data.SequenceStart,
				sequenceEnd:   raw.Data.SequenceEnd,
				bids:          bids,
				asks:          asks,
			})
		}
		return BookDelta{}
	}

	if raw.Data.SequenceEnd <= b.lastSequenceID {
		return BookDelta{}
	}

	for _, l := range bids {
		applyBidUpdate(b.bids, &b.bestBid, l.Price, l.Qty)
	}

	for _, l := range asks {
		applyAskUpdate(b.asks, &b.bestAsk, l.Price, l.Qty)
	}

	b.lastSequenceID = raw.Data.SequenceEnd
	delta := BookDelta{
		Symbol:         symbol,
		ExchangeTimeMs: raw.Data.Time,
		Bids:           bids,
		Asks:           asks,
		Bootstrap:      b.bootstrap,
	}
	b.bootstrap = false
	return delta
}

func kucoinParseChangeLevels(raw [][]string) []Level {
	levels := make([]Level, 0, len(raw))
	for _, l := range raw {
		if len(l) < 2 {
			continue
		}
		price, _ := strconv.ParseFloat(l[0], 64)
		qty, _ := strconv.ParseFloat(l[1], 64)
		levels = append(levels, Level{Price: price, Qty: qty})
	}
	return levels
}

type kucoinSpotDepthMsg struct {
	Data kucoinSpotDepthData `json:"data"`
}

type kucoinSpotDepthData struct {
	SequenceStart int64             `json:"sequenceStart"`
	SequenceEnd   int64             `json:"sequenceEnd"`
	Symbol        string            `json:"symbol"`
	Time          int64             `json:"time"`
	Changes       kucoinSpotChanges `json:"changes"`
}

type kucoinSpotChanges struct {
	Asks [][]string `json:"asks"`
	Bids [][]string `json:"bids"`
}

const kucoinSpotSnapshotInterval = 150 * time.Millisecond

func (m *KucoinSpotManager) waitSnapshotSlot(ctx context.Context) bool {
	m.snapshotMu.Lock()
	now := time.Now()
	if m.nextSnapshotAt.Before(now) {
		m.nextSnapshotAt = now
	}
	slot := m.nextSnapshotAt
	m.nextSnapshotAt = slot.Add(kucoinSpotSnapshotInterval)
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

func kucoinTopics(prefix string, symbols []string) []string {
	topics := make([]string, 0, (len(symbols)+kucoinSymbolsPerTopic-1)/kucoinSymbolsPerTopic)
	for start := 0; start < len(symbols); start += kucoinSymbolsPerTopic {
		end := min(start+kucoinSymbolsPerTopic, len(symbols))
		topics = append(topics, prefix+strings.Join(symbols[start:end], ","))
	}
	return topics
}
