package density

import (
	"fmt"
	"math/rand"
	"sort"
	"testing"
)

func legacyFindClusters(side Side, levels map[float64]float64, mid, avgLevel, minTotal float64, cfg ClusterConfig) []Cluster {
	if mid <= 0 || avgLevel <= 0 || cfg.LevelRatio <= 0 || cfg.MinLevels < 2 {
		return nil
	}
	elevatedMin := avgLevel * cfg.LevelRatio

	ordered := make([]priceLevel, 0, len(levels))
	for price, qty := range levels {
		if qty <= 0 {
			continue
		}
		if cfg.MaxDistance > 0 {
			dist := (price - mid) / mid * 100
			if dist < 0 {
				dist = -dist
			}
			if dist > cfg.MaxDistance {
				continue
			}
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
		if tick := legacyEstimateTick(ordered); tick > 0 && tick*cfg.MaxGapTicks < maxGap {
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

func legacyEstimateTick(ordered []priceLevel) float64 {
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

func TestFindClustersMatchesLegacy(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	cfg := ClusterConfig{LevelRatio: 33, MaxGapBps: 20, MaxGapTicks: 100, MinLevels: 3, MaxDistance: 20}
	found := 0
	for round := 0; round < 3000; round++ {
		levels := map[float64]float64{}
		mid := 100.0
		n := rng.Intn(30)
		for i := 0; i < n; i++ {
			price := mid + float64(rng.Intn(200)-100)/100
			qty := float64(rng.Intn(30)) / 100
			if rng.Intn(5) == 0 {
				qty = 1 + float64(rng.Intn(4))
			}
			if rng.Intn(10) == 0 {
				qty = 0
			}
			levels[price] = qty
		}
		for _, side := range []Side{Bid, Ask} {
			got := fmt.Sprintf("%+v", FindClusters(side, levels, mid, 1, 50, cfg))
			want := fmt.Sprintf("%+v", legacyFindClusters(side, levels, mid, 1, 50, cfg))
			if got != "[]" {
				found++
			}
			if got != want {
				t.Fatalf("round %d side %s: new %s legacy %s", round, side, got, want)
			}
		}
	}
	_ = sort.Float64s
	if found == 0 {
		t.Fatalf("generator produced no clusters")
	}
}
