package window

import (
	"sync"
	"time"
)

const (
	secondTierLimit = 300
	baselinePeriods = 24
)

type bucket struct {
	slot       int64
	volumeUSD  float64
	buyUSD     float64
	sellUSD    float64
	tradeCount int64
	maxSideUSD float64
	maxIsBuy   bool
	warmed     bool
	hasFlow    bool
	open       float64
	high       float64
	low        float64
	close      float64
}

func (b *bucket) reset(slot int64) {
	b.slot = slot
	b.volumeUSD = 0
	b.buyUSD = 0
	b.sellUSD = 0
	b.tradeCount = 0
	b.maxSideUSD = 0
	b.maxIsBuy = false
	b.warmed = false
	b.hasFlow = false
	b.open = 0
	b.high = 0
	b.low = 0
	b.close = 0
}

func (b *bucket) add(price, notional float64, isBuy bool) {
	b.volumeUSD += notional
	if isBuy {
		b.buyUSD += notional
	} else {
		b.sellUSD += notional
	}
	b.tradeCount++
	if notional > b.maxSideUSD {
		b.maxSideUSD = notional
		b.maxIsBuy = isBuy
	}
	if b.open == 0 {
		b.open = price
		b.high = price
		b.low = price
	}
	if price > b.high {
		b.high = price
	}
	if price < b.low {
		b.low = price
	}
	b.close = price
}

type symbolState struct {
	seconds    []bucket
	minutes    []bucket
	lastSecond int64
	lastMinute int64
	lastPrice  float64
	lastTrade  time.Time

	cachedMinute    int64
	cachedValid     bool
	cachedClosed    []windowAcc
	cachedExpVolume []float64
	cachedExpTrades []float64
}

type windowSpec struct {
	seconds    int
	minuteTier bool
	count      int
}

type windowAcc struct {
	volumeUSD     float64
	buyVolumeUSD  float64
	sellVolumeUSD float64
	tradeCount    int64
	maxTradeUSD   float64
	maxIsBuy      bool
	hasMax        bool
	partial       bool
	partialMax    bool
	open          float64
	high          float64
	low           float64
	close         float64
	filled        bool
}

func (w *windowAcc) addBucket(b *bucket) {
	w.volumeUSD += b.volumeUSD

	if b.warmed && !b.hasFlow {
		w.partial = true
	} else {
		w.buyVolumeUSD += b.buyUSD
		w.sellVolumeUSD += b.sellUSD
		w.tradeCount += b.tradeCount
	}

	if b.warmed {
		w.partialMax = true
	} else if b.maxSideUSD > w.maxTradeUSD {
		w.maxTradeUSD = b.maxSideUSD
		w.maxIsBuy = b.maxIsBuy
		w.hasMax = true
	}

	if !w.filled {
		w.filled = true
		w.close = b.close
		w.high = b.high
		w.low = b.low
	}
	if b.high > w.high {
		w.high = b.high
	}
	if b.low < w.low {
		w.low = b.low
	}
	w.open = b.open
}

func (w *windowAcc) mergeOlder(o *windowAcc) {
	w.volumeUSD += o.volumeUSD
	w.buyVolumeUSD += o.buyVolumeUSD
	w.sellVolumeUSD += o.sellVolumeUSD
	w.tradeCount += o.tradeCount

	if o.partial {
		w.partial = true
	}
	if o.partialMax {
		w.partialMax = true
	}
	if o.hasMax && o.maxTradeUSD > w.maxTradeUSD {
		w.maxTradeUSD = o.maxTradeUSD
		w.maxIsBuy = o.maxIsBuy
		w.hasMax = true
	}

	if !o.filled {
		return
	}
	if !w.filled {
		w.filled = true
		w.close = o.close
		w.high = o.high
		w.low = o.low
	} else {
		if o.high > w.high {
			w.high = o.high
		}
		if o.low < w.low {
			w.low = o.low
		}
	}
	w.open = o.open
}

func (w *windowAcc) values() Values {
	v := Values{
		VolumeUSD:     w.volumeUSD,
		BuyVolumeUSD:  w.buyVolumeUSD,
		SellVolumeUSD: w.sellVolumeUSD,
		TradeCount:    w.tradeCount,
		MaxTradeUSD:   w.maxTradeUSD,
		Partial:       w.partial,
		PartialMax:    w.partialMax,
	}
	if w.hasMax {
		if w.maxIsBuy {
			v.MaxTradeSide = "buy"
		} else {
			v.MaxTradeSide = "sell"
		}
	}
	if !w.filled {
		return v
	}

	v.DeltaUSD = w.buyVolumeUSD - w.sellVolumeUSD
	if w.open > 0 {
		v.PriceChangePct = (w.close - w.open) / w.open * 100
	}
	if w.low > 0 {
		v.RangePct = (w.high - w.low) / w.low * 100
	}
	return v
}

type Values struct {
	VolumeUSD      float64 `json:"volume_usd"`
	BuyVolumeUSD   float64 `json:"buy_volume_usd"`
	SellVolumeUSD  float64 `json:"sell_volume_usd"`
	DeltaUSD       float64 `json:"delta_usd"`
	TradeCount     int64   `json:"trade_count"`
	MaxTradeUSD    float64 `json:"max_trade_usd"`
	MaxTradeSide   string  `json:"max_trade_side,omitempty"`
	PriceChangePct float64 `json:"price_change_pct"`
	RangePct       float64 `json:"range_pct"`
	AvgVolumeUSD   float64 `json:"avg_volume_usd"`
	ExpectedVolume float64 `json:"expected_volume_usd,omitempty"`
	ExpectedTrades float64 `json:"expected_trade_count,omitempty"`
	Partial        bool    `json:"partial,omitempty"`
	PartialMax     bool    `json:"partial_max,omitempty"`
}

type MinuteFlow struct {
	VolumeUSD  float64
	BuyUSD     float64
	SellUSD    float64
	TradeCount int64
	Open       float64
	High       float64
	Low        float64
	Close      float64
	HasFlow    bool
}

type Aggregator struct {
	specs       []windowSpec
	secondSlots int
	minuteSlots int

	mu            sync.Mutex
	symbols       map[string]*symbolState
	enabled       []bool
	snapshotOrder []snapshotEntry
}

func (a *Aggregator) SetEnabledWindows(seconds []int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, spec := range a.specs {
		wanted := false
		for _, s := range seconds {
			if s == spec.seconds {
				wanted = true
				break
			}
		}
		a.enabled[i] = wanted
	}
	for _, st := range a.symbols {
		st.cachedValid = false
	}
}

func (a *Aggregator) EnabledWindows() []bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]bool, len(a.enabled))
	copy(out, a.enabled)
	return out
}

func NewAggregator(windowSeconds []int) *Aggregator {
	secondSlots := 0
	minuteSlots := 0
	for _, w := range windowSeconds {
		if w <= secondTierLimit {
			if w > secondSlots {
				secondSlots = w
			}
			continue
		}
		minutes := (w + 59) / 60
		if minutes > minuteSlots {
			minuteSlots = minutes
		}
	}
	if secondSlots == 0 {
		secondSlots = 1
	}
	if minuteSlots == 0 {
		minuteSlots = 1
	}

	specs := make([]windowSpec, len(windowSeconds))
	for i, w := range windowSeconds {
		if w <= secondTierLimit {
			specs[i] = windowSpec{seconds: w, count: w}
			continue
		}
		specs[i] = windowSpec{seconds: w, minuteTier: true, count: (w + 59) / 60}
	}

	enabled := make([]bool, len(specs))
	for i := range enabled {
		enabled[i] = true
	}

	return &Aggregator{
		specs:       specs,
		secondSlots: secondSlots,
		minuteSlots: minuteSlots,
		symbols:     make(map[string]*symbolState),
		enabled:     enabled,
	}
}

func (a *Aggregator) MinuteSlots() int {
	return a.minuteSlots
}

func slotIndex(slot int64, size int) int {
	n := int64(size)
	return int(((slot % n) + n) % n)
}

func newBuckets(size int) []bucket {
	out := make([]bucket, size)
	for i := range out {
		out[i].slot = -1
	}
	return out
}

func (a *Aggregator) state(symbol string) *symbolState {
	st := a.symbols[symbol]
	if st == nil {
		st = &symbolState{
			seconds:         newBuckets(a.secondSlots),
			minutes:         newBuckets(a.minuteSlots),
			cachedClosed:    make([]windowAcc, len(a.specs)),
			cachedExpVolume: make([]float64, len(a.specs)),
			cachedExpTrades: make([]float64, len(a.specs)),
		}
		a.symbols[symbol] = st
	}
	return st
}

func (a *Aggregator) AddTrade(symbol string, price, qty float64, isBuy bool, ts time.Time) {
	if price <= 0 || qty <= 0 {
		return
	}
	second := ts.Unix()
	minute := second / 60
	notional := price * qty

	a.mu.Lock()
	defer a.mu.Unlock()

	st := a.state(symbol)

	if second >= st.lastSecond-int64(a.secondSlots) {
		if second > st.lastSecond {
			st.lastSecond = second
		}
		b := &st.seconds[slotIndex(second, a.secondSlots)]
		if b.slot != second {
			b.reset(second)
		}
		b.add(price, notional, isBuy)
	}

	if minute >= st.lastMinute-int64(a.minuteSlots) {
		if minute > st.lastMinute {
			st.lastMinute = minute
		}
		m := &st.minutes[slotIndex(minute, a.minuteSlots)]
		if m.slot != minute {
			m.reset(minute)
			st.cachedValid = false
		} else if minute != st.cachedMinute {
			st.cachedValid = false
		}
		m.add(price, notional, isBuy)
	}

	st.lastPrice = price
	st.lastTrade = ts
}

func (a *Aggregator) RestoreMinute(symbol string, minute int64, flow MinuteFlow, maxTradeUSD float64, maxIsBuy bool) {
	if flow.Close <= 0 {
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	st := a.state(symbol)
	m := &st.minutes[slotIndex(minute, a.minuteSlots)]
	if m.slot == minute {
		return
	}
	m.reset(minute)
	m.volumeUSD = flow.VolumeUSD
	m.buyUSD = flow.BuyUSD
	m.sellUSD = flow.SellUSD
	m.tradeCount = flow.TradeCount
	m.maxSideUSD = maxTradeUSD
	m.maxIsBuy = maxIsBuy
	m.open = flow.Open
	m.high = flow.High
	m.low = flow.Low
	m.close = flow.Close
	st.cachedValid = false
	if minute > st.lastMinute {
		st.lastMinute = minute
	}
}

type ClosedMinute struct {
	Symbol      string
	Minute      int64
	VolumeUSD   float64
	BuyUSD      float64
	SellUSD     float64
	TradeCount  int64
	MaxTradeUSD float64
	MaxIsBuy    bool
	Open        float64
	High        float64
	Low         float64
	Close       float64
}

func (a *Aggregator) ClosedMinutes(minute int64) []ClosedMinute {
	a.mu.Lock()
	defer a.mu.Unlock()

	out := make([]ClosedMinute, 0, len(a.symbols))
	for symbol, st := range a.symbols {
		b := &st.minutes[slotIndex(minute, a.minuteSlots)]
		if b.slot != minute || b.warmed || b.close == 0 {
			continue
		}
		out = append(out, ClosedMinute{
			Symbol:      symbol,
			Minute:      minute,
			VolumeUSD:   b.volumeUSD,
			BuyUSD:      b.buyUSD,
			SellUSD:     b.sellUSD,
			TradeCount:  b.tradeCount,
			MaxTradeUSD: b.maxSideUSD,
			MaxIsBuy:    b.maxIsBuy,
			Open:        b.open,
			High:        b.high,
			Low:         b.low,
			Close:       b.close,
		})
	}
	return out
}

func (a *Aggregator) WarmMinute(symbol string, minute int64, flow MinuteFlow) {
	if flow.VolumeUSD <= 0 || flow.Close <= 0 {
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	st := a.state(symbol)
	m := &st.minutes[slotIndex(minute, a.minuteSlots)]
	if m.slot == minute {
		return
	}
	m.reset(minute)
	m.warmed = true
	m.hasFlow = flow.HasFlow
	m.volumeUSD = flow.VolumeUSD
	m.buyUSD = flow.BuyUSD
	m.sellUSD = flow.SellUSD
	m.tradeCount = flow.TradeCount
	m.open = flow.Open
	m.high = flow.High
	m.low = flow.Low
	m.close = flow.Close
	st.cachedValid = false
	if minute > st.lastMinute {
		st.lastMinute = minute
	}
}

type SymbolSnapshot struct {
	Symbol string
	Price  float64
	Values []Values
}

func (a *Aggregator) Snapshot(now time.Time, dst []SymbolSnapshot) []SymbolSnapshot {
	nowSecond := now.Unix()
	nowMinute := nowSecond / 60

	a.mu.Lock()
	order := a.snapshotOrder[:0]
	for symbol, st := range a.symbols {
		order = append(order, snapshotEntry{symbol: symbol, state: st})
	}
	a.snapshotOrder = order
	a.mu.Unlock()

	for start := 0; start < len(order); start += snapshotChunk {
		end := start + snapshotChunk
		if end > len(order) {
			end = len(order)
		}
		a.mu.Lock()
		dst = a.appendChunk(dst, order[start:end], nowSecond, nowMinute)
		a.mu.Unlock()
	}
	return dst
}

type snapshotEntry struct {
	symbol string
	state  *symbolState
}

const snapshotChunk = 64

func (a *Aggregator) appendChunk(dst []SymbolSnapshot, entries []snapshotEntry, nowSecond, nowMinute int64) []SymbolSnapshot {
	for _, item := range entries {
		symbol, st := item.symbol, item.state
		if !st.cachedValid || st.cachedMinute != nowMinute {
			a.refreshCache(st, nowMinute)
		}

		n := len(dst)
		if n < cap(dst) {
			dst = dst[:n+1]
		} else {
			dst = append(dst, SymbolSnapshot{})
		}
		entry := &dst[n]
		entry.Symbol = symbol
		entry.Price = st.lastPrice
		if cap(entry.Values) < len(a.specs) {
			entry.Values = make([]Values, len(a.specs))
		}
		entry.Values = entry.Values[:len(a.specs)]

		hasData := false
		for i, spec := range a.specs {
			if !a.enabled[i] {
				entry.Values[i] = Values{}
				continue
			}

			var acc windowAcc
			var v Values

			if spec.minuteTier {
				collectAcc(&acc, st.minutes, a.minuteSlots, nowMinute, 1)
				acc.mergeOlder(&st.cachedClosed[i])
				v = acc.values()
				if spec.count > 0 {
					v.AvgVolumeUSD = v.VolumeUSD / float64(spec.count)
				}
			} else {
				collectAcc(&acc, st.seconds, a.secondSlots, nowSecond, spec.count)
				v = acc.values()
				v.AvgVolumeUSD = v.VolumeUSD
			}

			v.ExpectedVolume = st.cachedExpVolume[i]
			v.ExpectedTrades = st.cachedExpTrades[i]

			if v.TradeCount > 0 || v.VolumeUSD > 0 {
				hasData = true
			}
			entry.Values[i] = v
		}

		if !hasData {
			dst = dst[:n]
		}
	}
	return dst
}

func (a *Aggregator) refreshCache(st *symbolState, nowMinute int64) {
	for i, spec := range a.specs {
		if !a.enabled[i] {
			st.cachedClosed[i] = windowAcc{}
			st.cachedExpVolume[i], st.cachedExpTrades[i] = 0, 0
			continue
		}
		if spec.minuteTier {
			st.cachedClosed[i] = windowAcc{}
			collectAcc(&st.cachedClosed[i], st.minutes, a.minuteSlots, nowMinute-1, spec.count-1)
		}
		st.cachedExpVolume[i], st.cachedExpTrades[i] = expectedBaseline(st.minutes, a.minuteSlots, nowMinute, spec.seconds)
	}
	st.cachedMinute = nowMinute
	st.cachedValid = true
}

func expectedBaseline(minutes []bucket, size int, nowMinute int64, windowSeconds int) (float64, float64) {
	windowMinutes := (windowSeconds + 59) / 60
	if windowMinutes < 1 {
		windowMinutes = 1
	}
	lookback := baselinePeriods * windowMinutes
	if lookback > size {
		return 0, 0
	}

	var sumVolume float64
	var sumTrades float64
	var filled, filledTrades int
	for offset := windowMinutes; offset < windowMinutes+lookback; offset++ {
		slot := nowMinute - int64(offset)
		b := &minutes[slotIndex(slot, size)]
		if b.slot != slot {
			continue
		}
		sumVolume += b.volumeUSD
		filled++
		if !b.warmed || b.hasFlow {
			sumTrades += float64(b.tradeCount)
			filledTrades++
		}
	}

	if filled < lookback/2 {
		return 0, 0
	}

	scale := float64(windowSeconds) / 60
	expectedVolume := sumVolume / float64(lookback) * scale

	var expectedTrades float64
	if filledTrades >= lookback/2 {
		expectedTrades = sumTrades / float64(lookback) * scale
	}
	return expectedVolume, expectedTrades
}

func collectAcc(acc *windowAcc, buckets []bucket, size int, newestSlot int64, count int) {
	for offset := 0; offset < count; offset++ {
		slot := newestSlot - int64(offset)
		b := &buckets[slotIndex(slot, size)]
		if b.slot != slot || b.close == 0 {
			continue
		}
		acc.addBucket(b)
	}
}

func (a *Aggregator) Remove(symbol string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.symbols, symbol)
}

func (a *Aggregator) PruneStale(now time.Time, staleAfter time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	threshold := now.Add(-staleAfter)
	for symbol, st := range a.symbols {
		if st.lastTrade.Before(threshold) {
			delete(a.symbols, symbol)
		}
	}
}
