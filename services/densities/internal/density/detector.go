package density

import (
	"container/heap"
	"math"
	"strconv"
	"sync"

	"warden/services/densities/internal/orderbook"
)

type DetectorConfig struct {
	MinNotional          float64
	LegacyMinVolume      float64
	LegacySymbolsMins    map[string]float64
	SmallRatio           float64
	MediumRatio          float64
	LargeRatio           float64
	ExitFactor           float64
	UpdateMinChangePct   float64
	MaxDistancePercent   float64
	IgnoredBaseAssets    map[string]struct{}
	ContinuitySeconds    float64
	ErosionEatenFraction float64
	ErosionWindowSeconds float64
	Clusters             ClusterTrackerConfig
}

type Detector struct {
	cfg             DetectorConfig
	mu              sync.Mutex
	tracked         map[string]*TrackedDensity
	trackedBySymbol map[string]map[string]*TrackedDensity
	pendingBySymbol map[string]*candidateConfirmationHeap
	baselines       map[string]float64
	clusters        map[string][]*TrackedCluster
}

type levelThresholds struct {
	avg     float64
	v2Enter float64
	v2Exit  float64
	legacy  float64
	enter   float64
	exit    float64
}

type candidateConfirmation struct {
	key       string
	confirmAt float64
}

type candidateConfirmationHeap []candidateConfirmation

func (h candidateConfirmationHeap) Len() int            { return len(h) }
func (h candidateConfirmationHeap) Less(i, j int) bool  { return h[i].confirmAt < h[j].confirmAt }
func (h candidateConfirmationHeap) Swap(i, j int)       { h[i], h[j] = h[j], h[i] }
func (h *candidateConfirmationHeap) Push(x interface{}) { *h = append(*h, x.(candidateConfirmation)) }
func (h *candidateConfirmationHeap) Pop() interface{} {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

func NewDetector(cfg DetectorConfig) *Detector {
	return &Detector{
		cfg:             cfg,
		tracked:         make(map[string]*TrackedDensity),
		trackedBySymbol: make(map[string]map[string]*TrackedDensity),
		pendingBySymbol: make(map[string]*candidateConfirmationHeap),
		baselines:       make(map[string]float64),
		clusters:        make(map[string][]*TrackedCluster),
	}
}

func (d *Detector) SetBaseline(symbol string, avgLevel float64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if avgLevel <= 0 {
		return
	}
	d.baselines[symbol] = avgLevel
}

func (d *Detector) HasBaseline(symbol string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := d.baselines[symbol]
	return ok
}

func (d *Detector) legacyBaseFor(baseAsset string) float64 {
	if d.cfg.LegacyMinVolume <= 0 {
		return math.Inf(1)
	}
	if v, ok := d.cfg.LegacySymbolsMins[baseAsset]; ok && v > 0 {
		return v
	}
	return d.cfg.LegacyMinVolume
}

func (d *Detector) thresholdsFor(symbol, baseAsset string) (levelThresholds, bool) {
	avg, ok := d.baselines[symbol]
	if !ok || avg <= 0 {
		return levelThresholds{}, false
	}
	v2Enter := avg * d.cfg.SmallRatio
	if v2Enter < d.cfg.MinNotional {
		v2Enter = d.cfg.MinNotional
	}
	exitFactor := d.cfg.ExitFactor
	if exitFactor <= 0 || exitFactor > 1 {
		exitFactor = 1
	}
	v2Exit := v2Enter * exitFactor
	legacy := d.legacyBaseFor(baseAsset)
	return levelThresholds{
		avg:     avg,
		v2Enter: v2Enter,
		v2Exit:  v2Exit,
		legacy:  legacy,
		enter:   math.Min(v2Enter, legacy),
		exit:    math.Min(v2Exit, legacy*exitFactor),
	}, true
}

func inLegacyBase(volumeUSDT, baseSize float64) bool {
	return baseSize > 0 && volumeUSDT >= baseSize
}

func (d *Detector) significantChange(published, volumeUSDT float64) bool {
	if published <= 0 {
		return volumeUSDT != published
	}
	return math.Abs(volumeUSDT-published)/published*100 >= d.cfg.UpdateMinChangePct
}

func (d *Detector) LegacyBaseSize(baseAsset string) float64 {
	return levelThresholds{legacy: d.legacyBaseFor(baseAsset)}.legacyBaseSize()
}

func (th levelThresholds) legacyBaseSize() float64 {
	if math.IsInf(th.legacy, 1) {
		return 0
	}
	return th.legacy
}

func (th levelThresholds) inV2(volumeUSDT float64, wasInV2 bool) bool {
	if wasInV2 {
		return volumeUSDT >= th.v2Exit
	}
	return volumeUSDT >= th.v2Enter
}

func (d *Detector) v2Class(volumeUSDT, avg float64, inV2 bool) SizeClass {
	if !inV2 {
		return ""
	}
	return d.classify(volumeUSDT, avg)
}

func (d *Detector) classify(volumeUSDT, avg float64) SizeClass {
	if avg <= 0 {
		return SizeSmall
	}
	ratio := volumeUSDT / avg
	if d.cfg.LargeRatio > 0 && ratio >= d.cfg.LargeRatio {
		return SizeLarge
	}
	if d.cfg.MediumRatio > 0 && ratio >= d.cfg.MediumRatio {
		return SizeMedium
	}
	return SizeSmall
}

func (d *Detector) Restore(entries []TrackedDensity) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range entries {
		td := &entries[i]
		td.peakVolumeUSDT = td.VolumeUSDT
		td.publishedVolumeUSDT = td.VolumeUSDT
		key := densityKey(td.Symbol, td.Side, td.Price)
		d.insertTracked(key, td)
	}
}

func (d *Detector) GetConfirmed() []TrackedDensity {
	d.mu.Lock()
	defer d.mu.Unlock()

	var result []TrackedDensity
	for _, td := range d.tracked {
		if td.State == Confirmed {
			result = append(result, *td)
		}
	}
	return result
}

func (d *Detector) GetConfirmedForSymbol(symbol string) []TrackedDensity {
	d.mu.Lock()
	defer d.mu.Unlock()

	var result []TrackedDensity
	for _, td := range d.trackedBySymbol[symbol] {
		if td.State == Confirmed {
			result = append(result, *td)
		}
	}
	return result
}

func (d *Detector) ForEachConfirmedForSymbol(symbol string, fn func(td *TrackedDensity)) {
	d.mu.Lock()
	defer d.mu.Unlock()

	for _, td := range d.trackedBySymbol[symbol] {
		if td.State == Confirmed {
			fn(td)
		}
	}
}

func (d *Detector) RecordTrade(symbol string, wallSide Side, price, notionalUSDT, now float64) *DensityEvent {
	if d.cfg.ErosionEatenFraction <= 0 || notionalUSDT <= 0 {
		return nil
	}

	key := densityKey(symbol, wallSide, price)

	d.mu.Lock()
	defer d.mu.Unlock()

	td, exists := d.tracked[key]
	if !exists || td.State != Confirmed {
		return nil
	}

	td.recentTrades = append(td.recentTrades, eatenSample{ts: now, usdt: notionalUSDT})
	cutoff := now - d.cfg.ErosionWindowSeconds
	start := 0
	var eaten float64
	for i := range td.recentTrades {
		if td.recentTrades[i].ts < cutoff {
			start = i + 1
			continue
		}
		eaten += td.recentTrades[i].usdt
	}
	if start > 0 {
		td.recentTrades = td.recentTrades[start:]
	}

	if td.peakVolumeUSDT <= 0 {
		return nil
	}
	if eaten < d.cfg.ErosionEatenFraction*td.peakVolumeUSDT {
		td.eroded = false
		return nil
	}
	if td.eroded {
		return nil
	}

	td.eroded = true
	ev := eventFromTracked(td)
	ev.EventType = Erosion
	return &ev
}

func (d *Detector) RemoveSymbol(symbol string) []DensityEvent {
	d.mu.Lock()
	defer d.mu.Unlock()

	events := d.removeSymbolClusters(symbol)
	bucket := d.trackedBySymbol[symbol]
	if len(bucket) == 0 {
		delete(d.baselines, symbol)
		return events
	}

	for key, td := range bucket {
		if td.State == Confirmed {
			ev := eventFromTracked(td)
			ev.EventType = EventDisappeared
			events = append(events, ev)
		}
		d.deleteTracked(key, td)
	}
	delete(d.pendingBySymbol, symbol)
	delete(d.baselines, symbol)
	return events
}

func (d *Detector) withinRange(price, midPrice float64) bool {
	if d.cfg.MaxDistancePercent <= 0 || midPrice <= 0 {
		return true
	}
	distance := (price - midPrice) / midPrice * 100
	if distance < 0 {
		distance = -distance
	}
	return distance <= d.cfg.MaxDistancePercent
}

func (d *Detector) ScanBook(symbol string, view orderbook.BookView, baseAsset string, exchangeTimeMs int64) []DensityEvent {
	return d.scanLevels(symbol, baseAsset, exchangeTimeMs, midPriceFromBookView(view), func(visit func(side Side, price, qty float64)) {
		for price, qty := range view.BidLevels {
			visit(Bid, price, qty)
		}
		for price, qty := range view.AskLevels {
			visit(Ask, price, qty)
		}
	})
}

func (d *Detector) ApplyDiff(symbol string, delta orderbook.BookDelta, baseAsset string, exchangeTimeMs int64, midPrice float64) []DensityEvent {
	if d.isIgnored(baseAsset) {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	now := float64(exchangeTimeMs) / 1000.0
	th, ok := d.thresholdsFor(symbol, baseAsset)
	var events []DensityEvent

	for _, level := range delta.Bids {
		d.applyLevelChange(symbol, Bid, level.Price, level.Qty, th, ok, d.withinRange(level.Price, midPrice), now, &events)
	}
	for _, level := range delta.Asks {
		d.applyLevelChange(symbol, Ask, level.Price, level.Qty, th, ok, d.withinRange(level.Price, midPrice), now, &events)
	}

	d.flushReadyCandidates(symbol, now, &events)
	return events
}

func (d *Detector) scanLevels(symbol, baseAsset string, exchangeTimeMs int64, midPrice float64, iterate func(func(side Side, price, qty float64))) []DensityEvent {
	if d.isIgnored(baseAsset) {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	th, ok := d.thresholdsFor(symbol, baseAsset)
	if !ok {
		return nil
	}

	now := float64(exchangeTimeMs) / 1000.0
	seen := make(map[string]bool)
	var events []DensityEvent

	iterate(func(side Side, price, qty float64) {
		volumeUSDT := price * qty
		if volumeUSDT < th.exit || !d.withinRange(price, midPrice) {
			return
		}
		key := densityKey(symbol, side, price)
		if _, tracked := d.tracked[key]; !tracked && volumeUSDT < th.enter {
			return
		}
		seen[key] = true
		if ev := d.track(key, symbol, side, price, volumeUSDT, th, now); ev != nil {
			events = append(events, *ev)
		}
	})

	for key, td := range d.trackedBySymbol[symbol] {
		if seen[key] {
			continue
		}
		if td.State == Confirmed {
			ev := eventFromTracked(td)
			ev.EventType = EventDisappeared
			events = append(events, ev)
		}
		d.deleteTracked(key, td)
	}

	d.flushReadyCandidates(symbol, now, &events)
	return events
}

func (d *Detector) track(key, symbol string, side Side, price, volumeUSDT float64, th levelThresholds, now float64) *DensityEvent {
	td, exists := d.tracked[key]

	if !exists {
		inV2 := th.inV2(volumeUSDT, false)
		td := &TrackedDensity{
			Symbol:     symbol,
			Price:      price,
			VolumeUSDT: volumeUSDT,
			Side:       side,
			State:      Candidate,
			BaseSize:   th.legacyBaseSize(),
			AvgLevel:   th.avg,
			InV2:       inV2,
			SizeClass:  d.v2Class(volumeUSDT, th.avg, inV2),
			CrossedAt:  [10]float64{now},
			LastSeen:   now,
			ConfirmAt:  now + d.cfg.ContinuitySeconds,
		}
		d.insertTracked(key, td)
		d.enqueueCandidate(td, key)
		return nil
	}

	prevClass := td.SizeClass
	prevBaseSize := td.BaseSize
	prevInLegacy := inLegacyBase(td.VolumeUSDT, td.BaseSize)
	td.VolumeUSDT = volumeUSDT
	td.LastSeen = now
	td.BaseSize = th.legacyBaseSize()
	td.AvgLevel = th.avg
	td.InV2 = th.inV2(volumeUSDT, td.InV2)
	td.SizeClass = d.v2Class(volumeUSDT, th.avg, td.InV2)
	if volumeUSDT > td.peakVolumeUSDT {
		td.peakVolumeUSDT = volumeUSDT
	}

	if td.State == Confirmed && (d.significantChange(td.publishedVolumeUSDT, volumeUSDT) || td.SizeClass != prevClass ||
		td.BaseSize != prevBaseSize || inLegacyBase(volumeUSDT, td.BaseSize) != prevInLegacy) {
		td.publishedVolumeUSDT = volumeUSDT
		setCrossedThresholds(td, volumeUSDT, now)
		ev := eventFromTracked(td)
		ev.EventType = Updated
		return &ev
	}

	return nil
}

func (d *Detector) insertTracked(key string, td *TrackedDensity) {
	d.tracked[key] = td

	bucket := d.trackedBySymbol[td.Symbol]
	if bucket == nil {
		bucket = make(map[string]*TrackedDensity)
		d.trackedBySymbol[td.Symbol] = bucket
	}
	bucket[key] = td
}

func (d *Detector) deleteTracked(key string, td *TrackedDensity) {
	delete(d.tracked, key)

	bucket := d.trackedBySymbol[td.Symbol]
	if bucket == nil {
		return
	}

	delete(bucket, key)
	if len(bucket) == 0 {
		delete(d.trackedBySymbol, td.Symbol)
	}
}

func (d *Detector) isIgnored(baseAsset string) bool {
	if len(d.cfg.IgnoredBaseAssets) == 0 {
		return false
	}
	_, ok := d.cfg.IgnoredBaseAssets[baseAsset]
	return ok
}

func (d *Detector) applyLevelChange(symbol string, side Side, price, qty float64, th levelThresholds, hasThresholds, inRange bool, now float64, events *[]DensityEvent) {
	key := densityKey(symbol, side, price)
	volumeUSDT := price * qty
	td, exists := d.tracked[key]
	if qty > 0 && !hasThresholds {
		return
	}
	if qty <= 0 || !inRange || volumeUSDT < th.exit || (!exists && volumeUSDT < th.enter) {
		if !exists {
			return
		}
		if td.State == Confirmed {
			ev := eventFromTracked(td)
			ev.EventType = EventDisappeared
			*events = append(*events, ev)
		}
		d.deleteTracked(key, td)
		return
	}

	if ev := d.track(key, symbol, side, price, volumeUSDT, th, now); ev != nil {
		*events = append(*events, *ev)
	}
}

func (d *Detector) enqueueCandidate(td *TrackedDensity, key string) {
	h := d.pendingBySymbol[td.Symbol]
	if h == nil {
		h = &candidateConfirmationHeap{}
		heap.Init(h)
		d.pendingBySymbol[td.Symbol] = h
	}
	heap.Push(h, candidateConfirmation{key: key, confirmAt: td.ConfirmAt})
}

func (d *Detector) flushReadyCandidates(symbol string, now float64, events *[]DensityEvent) {
	h := d.pendingBySymbol[symbol]
	if h == nil {
		return
	}

	for h.Len() > 0 {
		next := (*h)[0]
		if next.confirmAt > now {
			break
		}

		item := heap.Pop(h).(candidateConfirmation)
		td, exists := d.tracked[item.key]
		if !exists || td.Symbol != symbol || td.State != Candidate || td.ConfirmAt != item.confirmAt {
			continue
		}

		td.State = Confirmed
		td.LastSeen = now
		td.peakVolumeUSDT = td.VolumeUSDT
		td.publishedVolumeUSDT = td.VolumeUSDT
		setCrossedThresholds(td, td.VolumeUSDT, now)
		ev := eventFromTracked(td)
		ev.EventType = Appeared
		*events = append(*events, ev)
	}

	if h.Len() == 0 {
		delete(d.pendingBySymbol, symbol)
	}
}

func setCrossedThresholds(td *TrackedDensity, volumeUSDT, now float64) {
	if td.BaseSize <= 0 {
		return
	}
	mult := int(volumeUSDT / td.BaseSize)
	if mult > 10 {
		mult = 10
	}
	for i := 0; i < mult; i++ {
		if td.CrossedAt[i] == 0 {
			td.CrossedAt[i] = now
		}
	}
}

func densityKey(symbol string, side Side, price float64) string {
	return symbol + ":" + string(side) + ":" + strconv.FormatFloat(price, 'f', -1, 64)
}
