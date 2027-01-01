package orderbook

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"warden/exchange-clients/bitget"
	"warden/exchange-clients/client"
	"warden/services/densities/internal/exchange"
	symbolsync "warden/services/densities/internal/sync"
)

const bitgetSymbolsPerConn = 45

type BitgetFuturesManager struct {
	wsURL       string
	changes     <-chan symbolsync.SymbolChange
	onBookDelta func(BookDelta)

	mu    sync.RWMutex
	conns map[int]*client.WSConn
	books map[string]*bitgetFuturesBook
}

type bitgetFuturesBook struct {
	bids      map[float64]float64
	asks      map[float64]float64
	bestBid   bestLevel
	bestAsk   bestLevel
	synced    bool
	bootstrap bool
}

func NewBitgetFuturesManager(wsURL string, changes <-chan symbolsync.SymbolChange, onBookDelta func(BookDelta)) *BitgetFuturesManager {
	return &BitgetFuturesManager{
		wsURL:       wsURL,
		changes:     changes,
		onBookDelta: onBookDelta,
		conns:       make(map[int]*client.WSConn),
		books:       make(map[string]*bitgetFuturesBook),
	}
}

func (m *BitgetFuturesManager) Run(ctx context.Context, symbols []string) {
	uppers := make([]string, len(symbols))
	for i, sym := range symbols {
		uppers[i] = strings.ToUpper(sym)
	}

	m.mu.Lock()
	for _, sym := range uppers {
		m.books[sym] = &bitgetFuturesBook{
			bids: make(map[float64]float64),
			asks: make(map[float64]float64),
		}
	}
	m.mu.Unlock()

	chunks := splitSymbols(uppers, bitgetSymbolsPerConn)
	slog.Info("bitget futures orderbook: splitting connections", "symbols", len(uppers), "connections", len(chunks))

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

func (m *BitgetFuturesManager) shardLoop(ctx context.Context, idx int, symbols []string) {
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
				b.bootstrap = false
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
		slog.Error("bitget futures orderbook: shard disconnected, reconnecting", "shard", idx, "error", err, "backoff", backoff)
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

func (m *BitgetFuturesManager) shardStream(ctx context.Context, idx int, symbols []string) error {
	connCtx, connCancel := context.WithCancel(ctx)
	defer connCancel()

	m.mu.RLock()
	args := make([]bitget.Arg, 0, len(symbols))
	for _, s := range symbols {
		if _, ok := m.books[s]; ok {
			args = append(args, bitget.Arg{
				InstType: "USDT-FUTURES",
				Channel:  "books",
				InstId:   s,
			})
		}
	}
	m.mu.RUnlock()

	if len(args) == 0 {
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

	bitget.StartHeartbeat(connCtx, conn)

	go func() {
		if err := exchange.BitgetSubscribeBatched(conn, args); err != nil {
			if connCtx.Err() == nil {
				slog.Error("bitget futures orderbook: subscribe failed", "shard", idx, "error", err)
				conn.Close()
			}
			return
		}
		slog.Info("bitget futures orderbook: shard connected", "shard", idx, "symbols", len(args))
	}()

	for {
		data, err := bitget.ReadMessage(conn)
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

func (m *BitgetFuturesManager) handleChange(change symbolsync.SymbolChange) {
	upper := strings.ToUpper(change.Symbol)
	arg := bitget.Arg{
		InstType: "USDT-FUTURES",
		Channel:  "books",
		InstId:   upper,
	}

	if change.Active {
		m.mu.Lock()
		m.books[upper] = &bitgetFuturesBook{
			bids: make(map[float64]float64),
			asks: make(map[float64]float64),
		}
		conn := m.anyConn()
		m.mu.Unlock()

		if conn != nil {
			if err := bitget.Subscribe(conn, []bitget.Arg{arg}); err != nil {
				slog.Error("bitget futures orderbook: subscribe failed", "symbol", upper, "error", err)
			} else {
				slog.Info("bitget futures orderbook: subscribed", "symbol", upper)
			}
		}
	} else {
		m.mu.Lock()
		delete(m.books, upper)
		conns := m.allConns()
		m.mu.Unlock()

		for _, conn := range conns {
			if err := bitget.Unsubscribe(conn, []bitget.Arg{arg}); err != nil {
				slog.Error("bitget futures orderbook: unsubscribe failed", "symbol", upper, "error", err)
			}
		}
		slog.Info("bitget futures orderbook: unsubscribed", "symbol", upper)
	}
}

func (m *BitgetFuturesManager) anyConn() *client.WSConn {
	for _, c := range m.conns {
		if c != nil {
			return c
		}
	}
	return nil
}

func (m *BitgetFuturesManager) allConns() []*client.WSConn {
	var result []*client.WSConn
	for _, c := range m.conns {
		if c != nil {
			result = append(result, c)
		}
	}
	return result
}

func (m *BitgetFuturesManager) WithBook(symbol string, fn func(BookView)) bool {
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

func (m *BitgetFuturesManager) handleDepthMessage(data []byte) BookDelta {
	raw, err := decodeBitgetDepth(data)
	if err != nil {
		slog.Warn("bitget futures depth: unmarshal failed", "error", err)
		return BookDelta{}
	}
	if raw.Action == "" {
		return BookDelta{}
	}
	if len(raw.Data) == 0 {
		return BookDelta{}
	}

	symbol := raw.Arg.InstId
	d := raw.Data[0]
	ts, _ := strconv.ParseInt(d.Ts, 10, 64)

	m.mu.Lock()
	defer m.mu.Unlock()

	b, ok := m.books[symbol]
	if !ok {
		return BookDelta{}
	}

	if raw.Action == "snapshot" {
		bids := parseDepthLevels(d.Bids)
		asks := parseDepthLevels(d.Asks)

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
			ExchangeTimeMs: ts,
			Bootstrap:      true,
		}
	}

	if raw.Action == "update" && b.synced {
		bids := parseDepthLevels(d.Bids)
		asks := parseDepthLevels(d.Asks)

		for _, l := range bids {
			applyBidUpdate(b.bids, &b.bestBid, l.Price, l.Qty)
		}

		for _, l := range asks {
			applyAskUpdate(b.asks, &b.bestAsk, l.Price, l.Qty)
		}

		delta := BookDelta{
			Symbol:         symbol,
			ExchangeTimeMs: ts,
			Bids:           bids,
			Asks:           asks,
			Bootstrap:      b.bootstrap,
		}
		b.bootstrap = false
		return delta
	}

	return BookDelta{}
}

type bitgetDepthMsg struct {
	Action string            `json:"action"`
	Arg    bitget.Arg        `json:"arg"`
	Data   []bitgetDepthData `json:"data"`
}

type bitgetDepthData struct {
	Bids [][]string `json:"bids"`
	Asks [][]string `json:"asks"`
	Ts   string     `json:"ts"`
}
