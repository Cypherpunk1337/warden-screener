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
	"warden/exchange-clients/okx"
	"warden/services/densities/internal/exchange"
	symbolsync "warden/services/densities/internal/sync"
)

type OkxSwapManager struct {
	wsURL       string
	multipliers map[string]float64
	changes     <-chan symbolsync.OkxSwapChange
	onBookDelta func(BookDelta)

	mu    sync.RWMutex
	books map[string]*okxSwapBook
	conns map[int]*client.WSConn
}

type okxSwapBook struct {
	bids      map[float64]float64
	asks      map[float64]float64
	bestBid   bestLevel
	bestAsk   bestLevel
	synced    bool
	bootstrap bool
	lastSeqID int64
}

func NewOkxSwapManager(wsURL string, multipliers map[string]float64, changes <-chan symbolsync.OkxSwapChange, onBookDelta func(BookDelta)) *OkxSwapManager {
	return &OkxSwapManager{
		wsURL:       wsURL,
		multipliers: multipliers,
		changes:     changes,
		onBookDelta: onBookDelta,
		books:       make(map[string]*okxSwapBook),
		conns:       make(map[int]*client.WSConn),
	}
}

func (m *OkxSwapManager) Run(ctx context.Context, symbols []string) {
	uppers := make([]string, len(symbols))
	for i, sym := range symbols {
		uppers[i] = strings.ToUpper(sym)
	}

	m.mu.Lock()
	for _, sym := range uppers {
		m.books[sym] = &okxSwapBook{
			bids: make(map[float64]float64),
			asks: make(map[float64]float64),
		}
	}
	m.mu.Unlock()

	chunks := splitSymbols(uppers, okxSymbolsPerConn)
	slog.Info("okx swap orderbook: splitting connections", "symbols", len(uppers), "connections", len(chunks))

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

func (m *OkxSwapManager) handleChange(change symbolsync.OkxSwapChange) {
	upper := strings.ToUpper(change.Symbol)
	arg := okx.SubArg{Channel: "books", InstId: upper}

	if change.Active {
		m.mu.Lock()
		if change.Multiplier > 0 {
			m.multipliers[upper] = change.Multiplier
		}
		m.books[upper] = &okxSwapBook{
			bids: make(map[float64]float64),
			asks: make(map[float64]float64),
		}
		conn := m.anyConn()
		m.mu.Unlock()

		if conn != nil {
			if err := okx.Subscribe(conn, []okx.SubArg{arg}); err != nil {
				slog.Error("okx swap orderbook: subscribe failed", "symbol", upper, "error", err)
			} else {
				slog.Info("okx swap orderbook: subscribed", "symbol", upper)
			}
		}
	} else {
		m.mu.Lock()
		delete(m.books, upper)
		conns := m.allConns()
		m.mu.Unlock()

		for _, conn := range conns {
			okx.Unsubscribe(conn, []okx.SubArg{arg})
		}
		slog.Info("okx swap orderbook: unsubscribed", "symbol", upper)
	}
}

func (m *OkxSwapManager) anyConn() *client.WSConn {
	for _, c := range m.conns {
		if c != nil {
			return c
		}
	}
	return nil
}

func (m *OkxSwapManager) allConns() []*client.WSConn {
	var result []*client.WSConn
	for _, c := range m.conns {
		if c != nil {
			result = append(result, c)
		}
	}
	return result
}

func (m *OkxSwapManager) shardLoop(ctx context.Context, idx int, symbols []string) {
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
				b.lastSeqID = 0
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
		slog.Error("okx swap orderbook: shard disconnected, reconnecting", "shard", idx, "error", err, "backoff", backoff)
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

func (m *OkxSwapManager) shardStream(ctx context.Context, idx int, symbols []string) error {
	connCtx, connCancel := context.WithCancel(ctx)
	defer connCancel()

	m.mu.RLock()
	args := make([]okx.SubArg, 0, len(symbols))
	for _, s := range symbols {
		if _, ok := m.books[s]; ok {
			args = append(args, okx.SubArg{Channel: "books", InstId: s})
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

	okx.StartHeartbeat(connCtx, conn)

	m.mu.Lock()
	m.conns[idx] = conn
	m.mu.Unlock()

	defer func() {
		conn.Close()
		m.mu.Lock()
		m.conns[idx] = nil
		m.mu.Unlock()
	}()

	if err := exchange.OkxSubscribeBatched(conn, args); err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}

	slog.Info("okx swap orderbook: shard connected", "shard", idx, "symbols", len(symbols))

	for {
		data, err := okx.ReadMessage(conn)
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

func (m *OkxSwapManager) WithBook(symbol string, fn func(BookView)) bool {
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

func (m *OkxSwapManager) handleDepthMessage(data []byte) BookDelta {
	raw, err := decodeOkxDepth(data)
	if err != nil {
		slog.Warn("okx swap depth: unmarshal failed", "error", err)
		return BookDelta{}
	}
	if raw.Arg.Channel != "books" || len(raw.Data) == 0 {
		return BookDelta{}
	}

	symbol := raw.Arg.InstId
	d := raw.Data[0]

	var ts int64
	if d.Ts != "" {
		ts, _ = strconv.ParseInt(d.Ts, 10, 64)
	}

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

	if raw.Action == "snapshot" {
		bids := scaleOkxLevels(parseDepthLevels(d.Bids), mult)
		asks := scaleOkxLevels(parseDepthLevels(d.Asks), mult)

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
		b.lastSeqID = d.SeqID
		return BookDelta{
			Symbol:         symbol,
			ExchangeTimeMs: ts,
			Bootstrap:      true,
		}
	}

	if raw.Action == "update" && b.synced {
		if d.PrevSeqID != b.lastSeqID {
			slog.Warn("okx swap depth: discontinuity, marking unsynced",
				"symbol", symbol, "expected", b.lastSeqID, "got", d.PrevSeqID)
			b.synced = false
			return BookDelta{}
		}

		bids := scaleOkxLevels(parseDepthLevels(d.Bids), mult)
		asks := scaleOkxLevels(parseDepthLevels(d.Asks), mult)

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
		b.lastSeqID = d.SeqID
		return delta
	}

	return BookDelta{}
}

func scaleOkxLevels(levels []Level, multiplier float64) []Level {
	if multiplier == 1 {
		return levels
	}

	scaled := make([]Level, len(levels))
	for i, level := range levels {
		scaled[i] = Level{Price: level.Price, Qty: level.Qty * multiplier}
	}
	return scaled
}
