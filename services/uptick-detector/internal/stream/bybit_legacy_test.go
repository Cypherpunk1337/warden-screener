package stream

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"warden/services/uptick-detector/internal/detector"
)

type legacyBybitBook struct {
	bids    map[float64]float64
	asks    map[float64]float64
	scratch []float64
}

func newLegacyBybitBook() *legacyBybitBook {
	return &legacyBybitBook{
		bids: make(map[float64]float64, 64),
		asks: make(map[float64]float64, 64),
	}
}

func (b *legacyBybitBook) apply(msgType string, data bybitBookData) {
	if msgType == "snapshot" {
		clear(b.bids)
		clear(b.asks)
	}
	legacyApplyBybitLevels(b.bids, data.Bids)
	legacyApplyBybitLevels(b.asks, data.Asks)
}

func legacyApplyBybitLevels(side map[float64]float64, levels [][]string) {
	for _, lvl := range levels {
		if len(lvl) < 2 {
			continue
		}
		price := parseFloat(lvl[0])
		if price <= 0 {
			continue
		}
		size := parseFloat(lvl[1])
		if size <= 0 {
			delete(side, price)
			continue
		}
		side[price] = size
	}
}

func (b *legacyBybitBook) topNotional(side map[float64]float64, desc bool) float64 {
	b.scratch = b.scratch[:0]
	for price := range side {
		b.scratch = append(b.scratch, price)
	}
	if desc {
		sort.Sort(sort.Reverse(sort.Float64Slice(b.scratch)))
	} else {
		sort.Float64s(b.scratch)
	}

	var total float64
	for i, price := range b.scratch {
		if i == bybitWallDepth {
			break
		}
		total += price * side[price]
	}
	return total
}

func (m *BybitStreamManager) legacyProcessMessage(raw []byte, now time.Time, sh *bybitShard, states map[string]*detector.State, books map[string]*legacyBybitBook) error {
	var env bybitEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		slog.Warn("bybit message unmarshal failed", "error", err)
		return nil
	}

	if env.Topic == "" {
		var ctrl bybitControl
		if err := json.Unmarshal(raw, &ctrl); err != nil {
			return nil
		}
		if ctrl.RetCode != 0 && ctrl.Code != "" {
			return fmt.Errorf("bybit ws error %d: %s", ctrl.RetCode, ctrl.Code)
		}
		if ctrl.Op != "subscribe" || ctrl.Success == nil || *ctrl.Success {
			return nil
		}
		symbol := rejectedBybitSymbol(ctrl.RetMsg)
		slog.Error("bybit uptick subscribe rejected, batch has no data", "msg", ctrl.RetMsg, "symbol", symbol)
		if symbol != "" {
			sh.drop(symbol)
			delete(states, symbol)
			delete(books, symbol)
		}
		return fmt.Errorf("subscribe rejected: %s", ctrl.RetMsg)
	}

	if len(env.Data) == 0 {
		return nil
	}

	channel, instrument, ok := splitBybitTopic(env.Topic)
	if !ok {
		return nil
	}

	st, ok := states[instrument]
	if !ok {
		sym, found := m.store.Get(instrument)
		if !found || sym.TickSize <= 0 {
			return nil
		}
		st = detector.NewState(sym.TickSize, sym.Multiplier)
		states[instrument] = st
	}

	switch channel {
	case "priceLimit":
		var data bybitPriceLimitData
		if err := json.Unmarshal(env.Data, &data); err != nil {
			return nil
		}
		st.BuyLmt = parseFloat(data.BuyLmt)
		st.SellLmt = parseFloat(data.SellLmt)
	case "tickers":
		var data bybitTickerData
		if err := json.Unmarshal(env.Data, &data); err != nil {
			return nil
		}
		if px := parseFloat(data.Bid1Price); px > 0 {
			st.Bid = px
		}
		if px := parseFloat(data.Ask1Price); px > 0 {
			st.Ask = px
		}
	case "orderbook":
		var data bybitBookData
		if err := json.Unmarshal(env.Data, &data); err != nil {
			return nil
		}
		book, ok := books[instrument]
		if !ok {
			book = newLegacyBybitBook()
			books[instrument] = book
		}
		book.apply(env.Type, data)
		st.Bid5 = book.topNotional(book.bids, true) * st.Mult
		st.Ask5 = book.topNotional(book.asks, false) * st.Mult
	default:
		return nil
	}

	detector.Evaluate(instrument, st, now, m.detCfg, m.cb)
	return nil
}
