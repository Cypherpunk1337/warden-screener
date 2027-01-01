package density

import "sort"

type ClusterConfig struct {
	LevelRatio  float64
	MaxGapBps   float64
	MaxGapTicks float64
	MinLevels   int
	MaxDistance float64
}

type ClusterLevel struct {
	Price      float64 `json:"price"`
	VolumeUSDT float64 `json:"volume_usdt"`
}

type Cluster struct {
	Side       Side           `json:"side"`
	PriceFrom  float64        `json:"price_from"`
	PriceTo    float64        `json:"price_to"`
	VolumeUSDT float64        `json:"volume_usdt"`
	Levels     []ClusterLevel `json:"levels"`
}

type priceLevel struct {
	price    float64
	notional float64
}

func FindClusters(side Side, levels map[float64]float64, mid, avgLevel, minTotal float64, cfg ClusterConfig) []Cluster {
	if mid <= 0 || avgLevel <= 0 || cfg.LevelRatio <= 0 || cfg.MinLevels < 2 {
		return nil
	}
	elevatedMin := avgLevel * cfg.LevelRatio

	elevated := 0
	for price, qty := range levels {
		if qty > 0 && price*qty >= elevatedMin && withinClusterRange(price, mid, cfg.MaxDistance) {
			elevated++
		}
	}
	if elevated < cfg.MinLevels {
		return nil
	}

	ordered := make([]priceLevel, 0, len(levels))
	for price, qty := range levels {
		if qty <= 0 || !withinClusterRange(price, mid, cfg.MaxDistance) {
			continue
		}
		ordered = append(ordered, priceLevel{price: price, notional: price * qty})
	}
	if side == Bid {
		sort.Slice(ordered, func(i, j int) bool { return ordered[i].price > ordered[j].price })
	} else {
		sort.Slice(ordered, func(i, j int) bool { return ordered[i].price < ordered[j].price })
	}
	maxGap := mid * cfg.MaxGapBps / 10000
	if cfg.MaxGapTicks > 0 {
		if tick := estimateTick(ordered); tick > 0 && tick*cfg.MaxGapTicks < maxGap {
			maxGap = tick * cfg.MaxGapTicks
		}
	}

	var (
		clusters  []Cluster
		members   []ClusterLevel
		total     float64
		pending   float64
		lastPrice float64
	)
	flush := func() {
		if len(members) >= cfg.MinLevels && total >= minTotal {
			from, to := members[0].Price, members[len(members)-1].Price
			if from > to {
				from, to = to, from
			}
			clusters = append(clusters, Cluster{Side: side, PriceFrom: from, PriceTo: to, VolumeUSDT: total, Levels: members})
		}
		members = nil
		total = 0
		pending = 0
	}
	for _, lvl := range ordered {
		if lvl.notional < elevatedMin {
			if len(members) > 0 {
				pending += lvl.notional
			}
			continue
		}
		if len(members) > 0 {
			gap := lvl.price - lastPrice
			if gap < 0 {
				gap = -gap
			}
			if gap > maxGap*(1+1e-6) {
				flush()
			}
		}
		if len(members) > 0 {
			total += pending
		}
		pending = 0
		members = append(members, ClusterLevel{Price: lvl.price, VolumeUSDT: lvl.notional})
		total += lvl.notional
		lastPrice = lvl.price
	}
	flush()
	return clusters
}

func estimateTick(ordered []priceLevel) float64 {
	tick := 0.0
	for i := 1; i < len(ordered); i++ {
		d := ordered[i].price - ordered[i-1].price
		if d < 0 {
			d = -d
		}
		if d > 0 && (tick == 0 || d < tick) {
			tick = d
		}
	}
	return tick
}

func withinClusterRange(price, mid, maxDistance float64) bool {
	if maxDistance <= 0 {
		return true
	}
	dist := (price - mid) / mid * 100
	if dist < 0 {
		dist = -dist
	}
	return dist <= maxDistance
}
