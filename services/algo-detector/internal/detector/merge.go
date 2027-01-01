package detector

import (
	"sync"
	"time"
)

type Print struct {
	Symbol    string
	Side      string
	Notional  float64
	Qty       float64
	Price     float64
	Timestamp time.Time
}

type mergeState struct {
	side        string
	price       float64
	notional    float64
	qty         float64
	startedAt   time.Time
	lastTradeAt time.Time
	lastTradeID int64
}

type Merger struct {
	mu      sync.Mutex
	states  map[string]*mergeState
	window  time.Duration
	onPrint func(Print)
}

func NewMerger(window time.Duration, onPrint func(Print)) *Merger {
	return &Merger{
		states:  make(map[string]*mergeState),
		window:  window,
		onPrint: onPrint,
	}
}

func (m *Merger) Add(symbol string, price, qty float64, isBuy bool, ts time.Time, firstTradeID, lastTradeID int64) {
	if price <= 0 || qty <= 0 {
		return
	}
	side := "sell"
	if isBuy {
		side = "buy"
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	state, ok := m.states[symbol]
	if ok && m.continues(state, side, price, ts, firstTradeID) {
		state.price = price
		state.notional += price * qty
		state.qty += qty
		state.lastTradeID = lastTradeID
		state.lastTradeAt = ts
		return
	}

	if ok {
		m.flush(symbol, state)
	}

	m.states[symbol] = &mergeState{
		side:        side,
		price:       price,
		notional:    price * qty,
		qty:         qty,
		startedAt:   ts,
		lastTradeAt: ts,
		lastTradeID: lastTradeID,
	}
}

func (m *Merger) continues(state *mergeState, side string, price float64, ts time.Time, firstTradeID int64) bool {
	if state.side != side {
		return false
	}
	if side == "buy" && price < state.price {
		return false
	}
	if side == "sell" && price > state.price {
		return false
	}
	if ts.Sub(state.lastTradeAt) > m.window {
		return false
	}
	if state.lastTradeID > 0 && firstTradeID > 0 && firstTradeID != state.lastTradeID+1 {
		return false
	}
	return true
}

func (m *Merger) Flush(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for symbol, state := range m.states {
		if now.Sub(state.lastTradeAt) <= m.window {
			continue
		}
		m.flush(symbol, state)
	}
}

func (m *Merger) flush(symbol string, state *mergeState) {
	delete(m.states, symbol)
	if m.onPrint == nil {
		return
	}
	m.onPrint(Print{
		Symbol:    symbol,
		Side:      state.side,
		Notional:  state.notional,
		Qty:       state.qty,
		Price:     state.price,
		Timestamp: state.startedAt,
	})
}
