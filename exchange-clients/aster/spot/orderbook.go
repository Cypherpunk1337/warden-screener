package spot

import (
	"sort"
	"sync"
)

type OrderBook struct {
	mu           sync.RWMutex
	bids         map[float64]float64
	asks         map[float64]float64
	lastUpdateID int64
}

func NewOrderBook() *OrderBook {
	return &OrderBook{
		bids: make(map[float64]float64),
		asks: make(map[float64]float64),
	}
}

func (ob *OrderBook) ApplySnapshot(bids, asks []Level, lastUpdateID int64) {
	ob.mu.Lock()
	defer ob.mu.Unlock()

	ob.bids = make(map[float64]float64, len(bids))
	for _, l := range bids {
		if l.Qty > 0 {
			ob.bids[l.Price] = l.Qty
		}
	}

	ob.asks = make(map[float64]float64, len(asks))
	for _, l := range asks {
		if l.Qty > 0 {
			ob.asks[l.Price] = l.Qty
		}
	}

	ob.lastUpdateID = lastUpdateID
}

func (ob *OrderBook) ApplyDiff(bids, asks []Level) {
	ob.mu.Lock()
	defer ob.mu.Unlock()

	for _, l := range bids {
		if l.Qty == 0 {
			delete(ob.bids, l.Price)
		} else {
			ob.bids[l.Price] = l.Qty
		}
	}

	for _, l := range asks {
		if l.Qty == 0 {
			delete(ob.asks, l.Price)
		} else {
			ob.asks[l.Price] = l.Qty
		}
	}
}

func (ob *OrderBook) Bids() map[float64]float64 {
	ob.mu.RLock()
	defer ob.mu.RUnlock()

	result := make(map[float64]float64, len(ob.bids))
	for p, q := range ob.bids {
		result[p] = q
	}
	return result
}

func (ob *OrderBook) Asks() map[float64]float64 {
	ob.mu.RLock()
	defer ob.mu.RUnlock()

	result := make(map[float64]float64, len(ob.asks))
	for p, q := range ob.asks {
		result[p] = q
	}
	return result
}

func (ob *OrderBook) MidPrice() (float64, bool) {
	ob.mu.RLock()
	defer ob.mu.RUnlock()

	bestBid := ob.bestBid()
	bestAsk := ob.bestAsk()
	if bestBid == 0 || bestAsk == 0 {
		return 0, false
	}
	return (bestBid + bestAsk) / 2, true
}

func (ob *OrderBook) LastUpdateID() int64 {
	ob.mu.RLock()
	defer ob.mu.RUnlock()
	return ob.lastUpdateID
}

func (ob *OrderBook) SetLastUpdateID(id int64) {
	ob.mu.Lock()
	defer ob.mu.Unlock()
	ob.lastUpdateID = id
}

func (ob *OrderBook) bestBid() float64 {
	if len(ob.bids) == 0 {
		return 0
	}
	prices := make([]float64, 0, len(ob.bids))
	for p := range ob.bids {
		prices = append(prices, p)
	}
	sort.Float64s(prices)
	return prices[len(prices)-1]
}

func (ob *OrderBook) bestAsk() float64 {
	if len(ob.asks) == 0 {
		return 0
	}
	prices := make([]float64, 0, len(ob.asks))
	for p := range ob.asks {
		prices = append(prices, p)
	}
	sort.Float64s(prices)
	return prices[0]
}
