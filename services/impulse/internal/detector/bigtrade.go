package detector

import (
	"strings"
	"sync"
	"time"
)

type BigTrade struct {
	Symbol     string
	Side       string
	Notional   float64
	Qty        float64
	FirstPrice float64
	LastPrice  float64
	MovePct    float64
	Levels     int
	Trades     int
	Timestamp  time.Time
}

type bigTradeState struct {
	side        string
	firstPrice  float64
	lastPrice   float64
	notional    float64
	qty         float64
	levels      int
	trades      int
	startedAt   time.Time
	lastTradeAt time.Time
	lastTradeID int64
}

type BigTradeDetector struct {
	mu       sync.Mutex
	states   map[string]*bigTradeState
	window   time.Duration
	ignored  map[string]struct{}
	onDetect func(BigTrade)
}

func NewBigTradeDetector(window time.Duration, ignoredAssets []string, onDetect func(BigTrade)) *BigTradeDetector {
	ignored := make(map[string]struct{}, len(ignoredAssets))
	for _, asset := range ignoredAssets {
		trimmed := strings.ToUpper(strings.TrimSpace(asset))
		if trimmed == "" {
			continue
		}
		ignored[trimmed] = struct{}{}
	}
	return &BigTradeDetector{
		states:   make(map[string]*bigTradeState),
		window:   window,
		ignored:  ignored,
		onDetect: onDetect,
	}
}

func (d *BigTradeDetector) IsIgnored(baseAsset string) bool {
	_, skip := d.ignored[strings.ToUpper(baseAsset)]
	return skip
}

func (d *BigTradeDetector) Add(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
	if price <= 0 || qty <= 0 {
		return
	}
	side := "sell"
	if isBuy {
		side = "buy"
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	state, ok := d.states[symbol]
	if ok && d.continues(state, side, price, ts, firstTradeID) {
		if price != state.lastPrice {
			state.levels++
		}
		state.lastPrice = price
		state.notional += price * qty
		state.qty += qty
		state.trades++
		state.lastTradeID = lastTradeID
		state.lastTradeAt = ts
		return
	}

	if ok {
		d.flush(symbol, state)
	}

	d.states[symbol] = &bigTradeState{
		side:        side,
		firstPrice:  price,
		lastPrice:   price,
		notional:    price * qty,
		qty:         qty,
		levels:      1,
		trades:      1,
		startedAt:   ts,
		lastTradeAt: ts,
		lastTradeID: lastTradeID,
	}
}

func (d *BigTradeDetector) continues(state *bigTradeState, side string, price float64, ts time.Time, firstTradeID int64) bool {
	if state.side != side {
		return false
	}
	if side == "buy" && price < state.lastPrice {
		return false
	}
	if side == "sell" && price > state.lastPrice {
		return false
	}
	if ts.Sub(state.lastTradeAt) > d.window {
		return false
	}
	if state.lastTradeID > 0 && firstTradeID > 0 && firstTradeID != state.lastTradeID+1 {
		return false
	}
	return true
}

func (d *BigTradeDetector) Flush(now time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for symbol, state := range d.states {
		if now.Sub(state.lastTradeAt) <= d.window {
			continue
		}
		d.flush(symbol, state)
	}
}

func (d *BigTradeDetector) flush(symbol string, state *bigTradeState) {
	delete(d.states, symbol)
	if d.onDetect == nil {
		return
	}
	move := 0.0
	if state.firstPrice > 0 {
		move = (state.lastPrice - state.firstPrice) / state.firstPrice * 100
	}
	d.onDetect(BigTrade{
		Symbol:     symbol,
		Side:       state.side,
		Notional:   state.notional,
		Qty:        state.qty,
		FirstPrice: state.firstPrice,
		LastPrice:  state.lastPrice,
		MovePct:    move,
		Levels:     state.levels,
		Trades:     state.trades,
		Timestamp:  state.startedAt,
	})
}
