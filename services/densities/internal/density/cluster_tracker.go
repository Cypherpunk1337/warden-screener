package density

import (
	"strconv"
	"sync/atomic"
	"time"

	"warden/services/densities/internal/orderbook"
)

type ClusterTrackerConfig struct {
	Cluster  ClusterConfig
	MaxShare float64
}

type TrackedCluster struct {
	ID         string
	Symbol     string
	Side       Side
	PriceFrom  float64
	PriceTo    float64
	VolumeUSDT float64
	AvgLevel   float64
	SizeClass  SizeClass
	Levels     []ClusterLevel
	State      State
	FirstSeen  float64
	ConfirmAt  float64
	LastSeen   float64
}

var clusterSeq atomic.Uint64

func newClusterID(symbol string, side Side) string {
	return symbol + ":" + string(side) + ":" + strconv.FormatInt(time.Now().UnixNano(), 36) + strconv.FormatUint(clusterSeq.Add(1), 36)
}

func (c *TrackedCluster) nearestPrice() float64 {
	if c.Side == Bid {
		return c.PriceTo
	}
	return c.PriceFrom
}

func clusterEvent(c *TrackedCluster, eventType EventType) DensityEvent {
	ratio := 0.0
	if c.AvgLevel > 0 {
		ratio = c.VolumeUSDT / c.AvgLevel
	}
	levels := make([]ClusterLevel, len(c.Levels))
	copy(levels, c.Levels)
	return DensityEvent{
		Symbol:       c.Symbol,
		Side:         c.Side,
		Price:        c.nearestPrice(),
		VolumeUSDT:   c.VolumeUSDT,
		EventType:    eventType,
		SizeClass:    c.SizeClass,
		AvgLevelUSDT: c.AvgLevel,
		Ratio:        ratio,
		Crossed1xAt:  c.FirstSeen,
		Kind:         KindCluster,
		ClusterID:    c.ID,
		PriceFrom:    c.PriceFrom,
		PriceTo:      c.PriceTo,
		Levels:       levels,
	}
}

func dominated(cl Cluster, maxShare float64) bool {
	if maxShare <= 0 || maxShare >= 1 || cl.VolumeUSDT <= 0 {
		return false
	}
	for _, lvl := range cl.Levels {
		if lvl.VolumeUSDT/cl.VolumeUSDT > maxShare {
			return true
		}
	}
	return false
}

func overlaps(aFrom, aTo, bFrom, bTo float64) bool {
	return aFrom <= bTo && bFrom <= aTo
}

func (d *Detector) RestoreClusters(entries []TrackedCluster) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range entries {
		c := entries[i]
		d.clusters[c.Symbol] = append(d.clusters[c.Symbol], &c)
	}
}

func (d *Detector) ForEachConfirmedCluster(symbol string, fn func(c *TrackedCluster)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.clusters[symbol] {
		if c.State == Confirmed {
			fn(c)
		}
	}
}

func (d *Detector) ScanClusters(symbol string, view orderbook.BookView, baseAsset string, exchangeTimeMs int64) []DensityEvent {
	if d.isIgnored(baseAsset) || !view.HasBestBid || !view.HasBestAsk {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	th, ok := d.thresholdsFor(symbol, baseAsset)
	if !ok {
		return nil
	}
	mid := (view.BestBid.Price + view.BestAsk.Price) / 2
	now := float64(exchangeTimeMs) / 1000.0
	cfg := d.cfg.Clusters

	var found []Cluster
	found = append(found, FindClusters(Bid, view.BidLevels, mid, th.avg, th.v2Exit, cfg.Cluster)...)
	found = append(found, FindClusters(Ask, view.AskLevels, mid, th.avg, th.v2Exit, cfg.Cluster)...)

	existing := d.clusters[symbol]
	matched := make([]bool, len(existing))
	next := make([]*TrackedCluster, 0, len(found))
	var events []DensityEvent

	for _, cl := range found {
		if dominated(cl, cfg.MaxShare) {
			continue
		}
		var target *TrackedCluster
		for i, prev := range existing {
			if matched[i] || prev.Side != cl.Side || !overlaps(prev.PriceFrom, prev.PriceTo, cl.PriceFrom, cl.PriceTo) {
				continue
			}
			matched[i] = true
			target = prev
			break
		}
		if target == nil {
			if cl.VolumeUSDT < th.v2Enter {
				continue
			}
			target = &TrackedCluster{
				ID:        newClusterID(symbol, cl.Side),
				Symbol:    symbol,
				Side:      cl.Side,
				State:     Candidate,
				FirstSeen: now,
				ConfirmAt: now + d.cfg.ContinuitySeconds,
			}
		}
		prevVolume, prevFrom, prevTo, prevClass, prevFirstSeen := target.VolumeUSDT, target.PriceFrom, target.PriceTo, target.SizeClass, target.FirstSeen
		if oldest := d.oldestDensityIn(symbol, cl.Side, cl.PriceFrom, cl.PriceTo); oldest > 0 && oldest < target.FirstSeen {
			target.FirstSeen = oldest
		}
		target.PriceFrom = cl.PriceFrom
		target.PriceTo = cl.PriceTo
		target.VolumeUSDT = cl.VolumeUSDT
		target.Levels = cl.Levels
		target.AvgLevel = th.avg
		target.SizeClass = d.classify(cl.VolumeUSDT, th.avg)
		target.LastSeen = now
		switch {
		case target.State == Candidate && now >= target.ConfirmAt:
			target.State = Confirmed
			events = append(events, clusterEvent(target, Appeared))
		case target.State == Confirmed && (prevVolume != target.VolumeUSDT || prevFrom != target.PriceFrom || prevTo != target.PriceTo || prevClass != target.SizeClass || prevFirstSeen != target.FirstSeen):
			events = append(events, clusterEvent(target, Updated))
		}
		next = append(next, target)
	}

	for i, prev := range existing {
		if matched[i] {
			continue
		}
		if prev.State == Confirmed {
			events = append(events, clusterEvent(prev, EventDisappeared))
		}
	}

	if len(next) == 0 {
		delete(d.clusters, symbol)
	} else {
		d.clusters[symbol] = next
	}
	return events
}

func (d *Detector) oldestDensityIn(symbol string, side Side, from, to float64) float64 {
	oldest := 0.0
	for _, td := range d.trackedBySymbol[symbol] {
		if td.Side != side || td.Price < from || td.Price > to {
			continue
		}
		if at := td.CrossedAt[0]; at > 0 && (oldest == 0 || at < oldest) {
			oldest = at
		}
	}
	return oldest
}

func (d *Detector) removeSymbolClusters(symbol string) []DensityEvent {
	var events []DensityEvent
	for _, c := range d.clusters[symbol] {
		if c.State == Confirmed {
			events = append(events, clusterEvent(c, EventDisappeared))
		}
	}
	delete(d.clusters, symbol)
	return events
}
