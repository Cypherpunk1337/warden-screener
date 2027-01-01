package detector

import (
	"math"
	"sync"
	"time"
)

type AggTradeImpulse struct {
	Symbol          string
	Direction       string
	BasePrice       float64
	Price           float64
	Distance        float64
	Timestamp       time.Time
	TotalBuyVolume  float64
	TotalSellVolume float64
	NetVolume       float64
	TradesCount     int
}

type windowState struct {
	windowStart     int64
	basePrice       float64
	maxPercent      float64
	maxPrice        float64
	maxTimestamp    time.Time
	totalBuyVolume  float64
	totalSellVolume float64
	tradesCount     int
	lastTradeAt     time.Time
}

type AggTradeDetector struct {
	threshold float64
	onImpulse func(AggTradeImpulse)

	mu      sync.Mutex
	windows map[string]*windowState
}

func NewAggTradeDetector(threshold float64, onImpulse func(AggTradeImpulse)) *AggTradeDetector {
	return &AggTradeDetector{
		threshold: threshold,
		onImpulse: onImpulse,
		windows:   make(map[string]*windowState),
	}
}

func (d *AggTradeDetector) ProcessTrade(symbol string, price, qty float64, isBuy bool, ts time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()

	wsMs := ts.UnixMilli() / 1000 * 1000
	state := d.windows[symbol]

	if state == nil || wsMs > state.windowStart {
		if state != nil {
			d.closeWindow(symbol, state)
		}
		d.windows[symbol] = &windowState{
			windowStart:  wsMs,
			basePrice:    price,
			maxPrice:     price,
			maxTimestamp: ts,
			lastTradeAt:  ts,
		}
		state = d.windows[symbol]
	}

	state.lastTradeAt = ts

	if state.basePrice > 0 {
		percent := (price - state.basePrice) / state.basePrice * 100
		if math.Abs(percent) > math.Abs(state.maxPercent) {
			state.maxPercent = percent
			state.maxPrice = price
			state.maxTimestamp = ts
		}
	}

	nominal := price * qty
	if isBuy {
		state.totalBuyVolume += nominal
	} else {
		state.totalSellVolume += nominal
	}
	state.tradesCount++
}

func (d *AggTradeDetector) closeWindow(symbol string, state *windowState) {
	if math.Abs(state.maxPercent) < d.threshold {
		return
	}

	direction := "long"
	if state.maxPercent < 0 {
		direction = "short"
	}

	d.onImpulse(AggTradeImpulse{
		Symbol:          symbol,
		Direction:       direction,
		BasePrice:       state.basePrice,
		Price:           state.maxPrice,
		Distance:        state.maxPercent,
		Timestamp:       state.maxTimestamp,
		TotalBuyVolume:  state.totalBuyVolume,
		TotalSellVolume: state.totalSellVolume,
		NetVolume:       netVolumeByDirection(direction, state.totalBuyVolume, state.totalSellVolume),
		TradesCount:     state.tradesCount,
	})
}

func netVolumeByDirection(direction string, buyVolume, sellVolume float64) float64 {
	if direction == "short" {
		return math.Max(0, sellVolume-buyVolume)
	}
	return math.Max(0, buyVolume-sellVolume)
}

func (d *AggTradeDetector) RemoveSymbol(symbol string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.windows, symbol)
}

func (d *AggTradeDetector) PruneStale(now time.Time, staleAfter time.Duration) {
	d.mu.Lock()
	defer d.mu.Unlock()
	threshold := now.Add(-staleAfter)
	for sym, state := range d.windows {
		if state.lastTradeAt.Before(threshold) {
			delete(d.windows, sym)
		}
	}
}
