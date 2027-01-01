package stream

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"warden/exchange-clients/bybit"
	"warden/exchange-clients/client"

	"warden/services/uptick-detector/internal/detector"
	"warden/services/uptick-detector/internal/exchange"
	"warden/services/uptick-detector/internal/symbols"
)

const bybitWallDepth = 5

var bybitChannels = []string{"priceLimit", "tickers", "orderbook.50"}

type BybitStreamManager struct {
	wsURL          string
	symbolsPerConn int
	store          *symbols.Store
	detCfg         detector.Config
	cb             detector.Callbacks

	mu      sync.Mutex
	ctx     context.Context
	started bool
	pending []string
	shards  []*bybitShard
}

type bybitShard struct {
	msg     bybitMessage
	mu      sync.Mutex
	symbols map[string]struct{}
	conn    *client.WSConn

	removeCh chan string
}

func NewBybitStreamManager(wsURL string, symbolsPerConn int, store *symbols.Store, detCfg detector.Config, cb detector.Callbacks) *BybitStreamManager {
	return &BybitStreamManager{
		wsURL:          wsURL,
		symbolsPerConn: symbolsPerConn,
		store:          store,
		detCfg:         detCfg,
		cb:             cb,
	}
}

func bybitTopics(symbol string) []string {
	topics := make([]string, 0, len(bybitChannels))
	for _, ch := range bybitChannels {
		topics = append(topics, ch+"."+symbol)
	}
	return topics
}

func (m *BybitStreamManager) Run(ctx context.Context, symbolNames []string) {
	m.mu.Lock()
	m.ctx = ctx
	m.started = true
	all := mergeSymbols(symbolNames, m.pending)
	m.pending = nil

	batches := splitBatches(all, m.symbolsPerConn)
	slog.Info("bybit uptick stream starting", "connections", len(batches), "symbols", len(all), "symbols_per_conn", m.symbolsPerConn)

	m.shards = make([]*bybitShard, len(batches))
	for i, batch := range batches {
		sh := &bybitShard{
			symbols:  make(map[string]struct{}, len(batch)),
			removeCh: make(chan string, 64),
		}
		for _, s := range batch {
			sh.symbols[s] = struct{}{}
		}
		m.shards[i] = sh
		go m.shardLoop(ctx, sh)
	}
	m.mu.Unlock()

	<-ctx.Done()
}

func (m *BybitStreamManager) AddSymbol(ctx context.Context, symbol string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.started {
		m.pending = mergeSymbols(m.pending, []string{symbol})
		return
	}

	for _, sh := range m.shards {
		sh.mu.Lock()
		if _, ok := sh.symbols[symbol]; ok {
			sh.mu.Unlock()
			return
		}
		sh.mu.Unlock()
	}

	for _, sh := range m.shards {
		sh.mu.Lock()
		if len(sh.symbols) < m.symbolsPerConn {
			sh.symbols[symbol] = struct{}{}
			conn := sh.conn
			sh.mu.Unlock()
			if conn != nil {
				if err := bybit.Subscribe(conn, bybitTopics(symbol)); err != nil {
					slog.Warn("bybit subscribe new symbol failed", "symbol", symbol, "error", err)
				}
			}
			return
		}
		sh.mu.Unlock()
	}

	sh := &bybitShard{
		symbols:  map[string]struct{}{symbol: {}},
		removeCh: make(chan string, 64),
	}
	m.shards = append(m.shards, sh)
	go m.shardLoop(ctx, sh)
}

func (m *BybitStreamManager) RemoveSymbol(symbol string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i, s := range m.pending {
		if s == symbol {
			m.pending = append(m.pending[:i], m.pending[i+1:]...)
			break
		}
	}

	for _, sh := range m.shards {
		sh.mu.Lock()
		if _, ok := sh.symbols[symbol]; !ok {
			sh.mu.Unlock()
			continue
		}
		delete(sh.symbols, symbol)
		conn := sh.conn
		sh.mu.Unlock()

		select {
		case sh.removeCh <- symbol:
		default:
			slog.Warn("shard remove channel full", "symbol", symbol)
		}
		if conn != nil {
			if err := bybit.Unsubscribe(conn, bybitTopics(symbol)); err != nil {
				slog.Warn("bybit unsubscribe symbol failed", "symbol", symbol, "error", err)
			}
		}
		return
	}
}

func (m *BybitStreamManager) shardLoop(ctx context.Context, sh *bybitShard) {
	states := make(map[string]*detector.State)
	books := make(map[string]*bybitBook)
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		if len(m.activeShardSymbols(sh)) == 0 {
			slog.Info("bybit uptick shard has no active symbols, stopping")
			return
		}

		start := time.Now()
		err := m.streamShard(ctx, sh, states, books)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		slog.Warn("bybit uptick stream disconnected, reconnecting", "symbols", len(sh.snapshot()), "error", err, "backoff", backoff)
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

func (m *BybitStreamManager) activeShardSymbols(sh *bybitShard) []string {
	active := make(map[string]struct{})
	for _, s := range m.store.GetTrading() {
		active[s] = struct{}{}
	}

	result := make([]string, 0, len(active))
	for _, s := range sh.snapshot() {
		if _, ok := active[s]; ok {
			result = append(result, s)
		}
	}
	return result
}

func (sh *bybitShard) snapshot() []string {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	result := make([]string, 0, len(sh.symbols))
	for s := range sh.symbols {
		result = append(result, s)
	}
	return result
}

func (sh *bybitShard) drop(symbol string) {
	sh.mu.Lock()
	delete(sh.symbols, symbol)
	sh.mu.Unlock()
}

func (sh *bybitShard) setConn(conn *client.WSConn) {
	sh.mu.Lock()
	sh.conn = conn
	sh.mu.Unlock()
}

type bybitEnvelope struct {
	Topic string          `json:"topic"`
	Type  string          `json:"type"`
	Data  json.RawMessage `json:"data"`
}

type bybitControl struct {
	Op      string `json:"op"`
	Success *bool  `json:"success"`
	RetMsg  string `json:"ret_msg"`
	RetCode int    `json:"retCode"`
	Code    string `json:"retMsg"`
}

type bybitPriceLimitData struct {
	BuyLmt  string `json:"buyLmt"`
	SellLmt string `json:"sellLmt"`
}

type bybitTickerData struct {
	Bid1Price string `json:"bid1Price"`
	Ask1Price string `json:"ask1Price"`
}

type bybitBookData struct {
	Bids [][]string `json:"b"`
	Asks [][]string `json:"a"`
}

type bybitLevel struct {
	price float64
	size  float64
}

type bybitBook struct {
	bids  []bybitLevel
	asks  []bybitLevel
	dirty bool
}

func newBybitBook() *bybitBook {
	return &bybitBook{
		bids: make([]bybitLevel, 0, 64),
		asks: make([]bybitLevel, 0, 64),
	}
}

func (b *bybitBook) apply(snapshot bool, bids, asks []bybitPriceSize) {
	if snapshot {
		b.bids = b.bids[:0]
		b.asks = b.asks[:0]
	}
	b.bids = applyBybitLevels(b.bids, bids, true)
	b.asks = applyBybitLevels(b.asks, asks, false)
	b.dirty = true
}

func applyBybitLevels(side []bybitLevel, levels []bybitPriceSize, desc bool) []bybitLevel {
	for _, lvl := range levels {
		price := lvl.price
		if price <= 0 {
			continue
		}
		size := lvl.size
		i := sort.Search(len(side), func(i int) bool {
			if desc {
				return side[i].price <= price
			}
			return side[i].price >= price
		})
		found := i < len(side) && side[i].price == price
		if size <= 0 {
			if found {
				side = append(side[:i], side[i+1:]...)
			}
			continue
		}
		if found {
			side[i].size = size
			continue
		}
		side = append(side, bybitLevel{})
		copy(side[i+1:], side[i:])
		side[i] = bybitLevel{price: price, size: size}
	}
	return side
}

func topNotional(side []bybitLevel) float64 {
	var total float64
	for i, lvl := range side {
		if i == bybitWallDepth {
			break
		}
		total += lvl.price * lvl.size
	}
	return total
}

func rejectedBybitSymbol(retMsg string) string {
	idx := strings.Index(retMsg, "topic:")
	if idx < 0 {
		return ""
	}
	topic := retMsg[idx+len("topic:"):]
	if i := strings.IndexAny(topic, " ,"); i >= 0 {
		topic = topic[:i]
	}
	_, symbol, ok := splitBybitTopic(strings.TrimSpace(topic))
	if !ok {
		return ""
	}
	return symbol
}

func splitBybitTopic(topic string) (string, string, bool) {
	head := strings.Index(topic, ".")
	tail := strings.LastIndex(topic, ".")
	if head <= 0 || tail+1 >= len(topic) {
		return "", "", false
	}
	return topic[:head], topic[tail+1:], true
}

func (m *BybitStreamManager) streamShard(ctx context.Context, sh *bybitShard, states map[string]*detector.State, books map[string]*bybitBook) error {
	connCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	conn, err := client.DialWS(connCtx, m.wsURL)
	if err != nil {
		return err
	}
	defer conn.Close()

	sh.setConn(conn)
	defer sh.setConn(nil)

	bybit.StartHeartbeat(connCtx, conn)

	symbolNames := m.activeShardSymbols(sh)
	topics := make([]string, 0, len(symbolNames)*len(bybitChannels))
	for _, s := range symbolNames {
		topics = append(topics, bybitTopics(s)...)
	}

	go func() {
		if err := exchange.BybitSubscribeBatched(connCtx, conn, topics); err != nil {
			if connCtx.Err() == nil {
				slog.Warn("bybit uptick subscribe failed", "error", err)
			}
			conn.Close()
		}
	}()

	slog.Info("bybit uptick stream connected", "symbols", len(symbolNames))

	for {
		for {
			select {
			case symbol := <-sh.removeCh:
				delete(states, symbol)
				delete(books, symbol)
				continue
			default:
			}
			break
		}

		raw, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		if err := m.processMessage(raw, time.Now(), sh, states, books); err != nil {
			return err
		}
	}
}

func (m *BybitStreamManager) processMessage(raw []byte, now time.Time, sh *bybitShard, states map[string]*detector.State, books map[string]*bybitBook) error {
	msg := &sh.msg
	if !parseBybitMessage(raw, msg) {
		proceed, err := m.decodeGeneric(raw, sh, states, books, msg)
		if !proceed {
			return err
		}
	}
	if !msg.hasData {
		return nil
	}

	channel, instrumentBytes, ok := splitBybitTopicBytes(msg.topic)
	if !ok {
		return nil
	}

	st, ok := states[string(instrumentBytes)]
	if !ok {
		instrument := string(instrumentBytes)
		sym, found := m.store.Get(instrument)
		if !found || sym.TickSize <= 0 {
			return nil
		}
		st = detector.NewState(sym.TickSize, sym.Multiplier)
		states[instrument] = st
	}

	var book *bybitBook
	switch string(channel) {
	case "priceLimit":
		st.BuyLmt = msg.buyLmt
		st.SellLmt = msg.sellLmt
	case "tickers":
		if msg.bid1Price > 0 {
			st.Bid = msg.bid1Price
		}
		if msg.ask1Price > 0 {
			st.Ask = msg.ask1Price
		}
	case "orderbook":
		book = books[string(instrumentBytes)]
		if book == nil {
			book = newBybitBook()
			books[string(instrumentBytes)] = book
		}
		book.apply(string(msg.msgType) == "snapshot", msg.bids, msg.asks)
	default:
		return nil
	}

	if book == nil {
		book = books[string(instrumentBytes)]
	}
	if book != nil && book.dirty && detector.NeedsWall(st, m.detCfg) {
		st.Bid5 = topNotional(book.bids) * st.Mult
		st.Ask5 = topNotional(book.asks) * st.Mult
		book.dirty = false
	}
	detector.Evaluate(string(instrumentBytes), st, now, m.detCfg, m.cb)
	return nil
}

func (m *BybitStreamManager) decodeGeneric(raw []byte, sh *bybitShard, states map[string]*detector.State, books map[string]*bybitBook, msg *bybitMessage) (bool, error) {
	bids, asks := msg.bids[:0], msg.asks[:0]
	*msg = bybitMessage{bids: bids, asks: asks}

	var env bybitEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		slog.Warn("bybit message unmarshal failed", "error", err)
		return false, nil
	}

	if env.Topic == "" {
		var ctrl bybitControl
		if err := json.Unmarshal(raw, &ctrl); err != nil {
			return false, nil
		}
		if ctrl.RetCode != 0 && ctrl.Code != "" {
			return false, fmt.Errorf("bybit ws error %d: %s", ctrl.RetCode, ctrl.Code)
		}
		if ctrl.Op != "subscribe" || ctrl.Success == nil || *ctrl.Success {
			return false, nil
		}
		symbol := rejectedBybitSymbol(ctrl.RetMsg)
		slog.Error("bybit uptick subscribe rejected, batch has no data", "msg", ctrl.RetMsg, "symbol", symbol)
		if symbol != "" {
			sh.drop(symbol)
			delete(states, symbol)
			delete(books, symbol)
		}
		return false, fmt.Errorf("subscribe rejected: %s", ctrl.RetMsg)
	}

	msg.topic = []byte(env.Topic)
	msg.msgType = []byte(env.Type)
	if len(env.Data) == 0 {
		return true, nil
	}
	channel, _, ok := splitBybitTopic(env.Topic)
	if !ok {
		return false, nil
	}

	switch channel {
	case "priceLimit":
		var data bybitPriceLimitData
		if err := json.Unmarshal(env.Data, &data); err != nil {
			return false, nil
		}
		msg.buyLmt = parseFloat(data.BuyLmt)
		msg.sellLmt = parseFloat(data.SellLmt)
	case "tickers":
		var data bybitTickerData
		if err := json.Unmarshal(env.Data, &data); err != nil {
			return false, nil
		}
		msg.bid1Price = parseFloat(data.Bid1Price)
		msg.ask1Price = parseFloat(data.Ask1Price)
	case "orderbook":
		var data bybitBookData
		if err := json.Unmarshal(env.Data, &data); err != nil {
			return false, nil
		}
		msg.bids = appendGenericLevels(msg.bids, data.Bids)
		msg.asks = appendGenericLevels(msg.asks, data.Asks)
	}
	msg.hasData = true
	return true, nil
}

func appendGenericLevels(dst []bybitPriceSize, levels [][]string) []bybitPriceSize {
	for _, lvl := range levels {
		if len(lvl) < 2 {
			continue
		}
		dst = append(dst, bybitPriceSize{price: parseFloat(lvl[0]), size: parseFloat(lvl[1])})
	}
	return dst
}
