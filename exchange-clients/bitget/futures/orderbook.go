package futures

import (
	"hash/crc32"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type OrderBook struct {
	mu      sync.RWMutex
	bids    map[float64]float64
	asks    map[float64]float64
	rawBids map[string]string
	rawAsks map[string]string
}

func NewOrderBook() *OrderBook {
	return &OrderBook{
		bids:    make(map[float64]float64),
		asks:    make(map[float64]float64),
		rawBids: make(map[string]string),
		rawAsks: make(map[string]string),
	}
}

func (ob *OrderBook) ApplySnapshot(bids, asks []Level, rawBids, rawAsks [][]string) {
	ob.mu.Lock()
	defer ob.mu.Unlock()

	ob.bids = make(map[float64]float64, len(bids))
	ob.rawBids = make(map[string]string, len(rawBids))
	for i, l := range bids {
		if l.Qty > 0 {
			ob.bids[l.Price] = l.Qty
			if i < len(rawBids) && len(rawBids[i]) >= 2 {
				ob.rawBids[rawBids[i][0]] = rawBids[i][1]
			}
		}
	}

	ob.asks = make(map[float64]float64, len(asks))
	ob.rawAsks = make(map[string]string, len(rawAsks))
	for i, l := range asks {
		if l.Qty > 0 {
			ob.asks[l.Price] = l.Qty
			if i < len(rawAsks) && len(rawAsks[i]) >= 2 {
				ob.rawAsks[rawAsks[i][0]] = rawAsks[i][1]
			}
		}
	}
}

func (ob *OrderBook) ApplyDiff(bids, asks []Level, rawBids, rawAsks [][]string) {
	ob.mu.Lock()
	defer ob.mu.Unlock()

	for i, l := range bids {
		if l.Qty == 0 {
			delete(ob.bids, l.Price)
			if i < len(rawBids) && len(rawBids[i]) >= 1 {
				delete(ob.rawBids, rawBids[i][0])
			}
		} else {
			ob.bids[l.Price] = l.Qty
			if i < len(rawBids) && len(rawBids[i]) >= 2 {
				ob.rawBids[rawBids[i][0]] = rawBids[i][1]
			}
		}
	}

	for i, l := range asks {
		if l.Qty == 0 {
			delete(ob.asks, l.Price)
			if i < len(rawAsks) && len(rawAsks[i]) >= 1 {
				delete(ob.rawAsks, rawAsks[i][0])
			}
		} else {
			ob.asks[l.Price] = l.Qty
			if i < len(rawAsks) && len(rawAsks[i]) >= 2 {
				ob.rawAsks[rawAsks[i][0]] = rawAsks[i][1]
			}
		}
	}
}

func (ob *OrderBook) VerifyChecksum(expected int32) bool {
	ob.mu.RLock()
	defer ob.mu.RUnlock()

	bidPrices := sortedKeys(ob.rawBids, true)
	askPrices := sortedKeys(ob.rawAsks, false)

	maxBids := 25
	if len(bidPrices) < maxBids {
		maxBids = len(bidPrices)
	}
	maxAsks := 25
	if len(askPrices) < maxAsks {
		maxAsks = len(askPrices)
	}

	var parts []string
	i, j := 0, 0
	for i < maxBids || j < maxAsks {
		if i < maxBids {
			p := bidPrices[i]
			parts = append(parts, p, ob.rawBids[p])
			i++
		}
		if j < maxAsks {
			p := askPrices[j]
			parts = append(parts, p, ob.rawAsks[p])
			j++
		}
	}

	checksumStr := strings.Join(parts, ":")
	crc := crc32.ChecksumIEEE([]byte(checksumStr))
	return int32(crc) == expected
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

func (ob *OrderBook) bestBid() float64 {
	var best float64
	for p := range ob.bids {
		if p > best {
			best = p
		}
	}
	return best
}

func (ob *OrderBook) bestAsk() float64 {
	if len(ob.asks) == 0 {
		return 0
	}
	best := math.MaxFloat64
	for p := range ob.asks {
		if p < best {
			best = p
		}
	}
	return best
}

func sortedKeys(m map[string]string, descending bool) []string {
	type entry struct {
		key string
		val float64
	}
	entries := make([]entry, 0, len(m))
	for k := range m {
		f, err := strconv.ParseFloat(k, 64)
		if err != nil {
			continue
		}
		entries = append(entries, entry{key: k, val: f})
	}
	sort.Slice(entries, func(i, j int) bool {
		if descending {
			return entries[i].val > entries[j].val
		}
		return entries[i].val < entries[j].val
	})
	result := make([]string, len(entries))
	for i, e := range entries {
		result[i] = e.key
	}
	return result
}
