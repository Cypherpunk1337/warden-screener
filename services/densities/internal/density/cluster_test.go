package density

import "testing"

func clusterCfg() ClusterConfig {
	return ClusterConfig{LevelRatio: 25, MaxGapBps: 20, MinLevels: 3, MaxDistance: 10}
}

func TestFindClustersMergesAdjacentElevatedLevels(t *testing.T) {
	asks := map[float64]float64{
		1.000:  10,
		1.001:  3000,
		1.002:  3000,
		1.003:  10,
		1.0035: 3000,
		1.050:  3000,
	}
	got := FindClusters(Ask, asks, 0.999, 100, 5000, clusterCfg())
	if len(got) != 1 {
		t.Fatalf("expected one cluster, got %+v", got)
	}
	c := got[0]
	if c.PriceFrom != 1.001 || c.PriceTo != 1.0035 || len(c.Levels) != 3 {
		t.Fatalf("unexpected cluster bounds: %+v", c)
	}
	want := 1.001*3000 + 1.002*3000 + 1.003*10 + 1.0035*3000
	if diff := c.VolumeUSDT - want; diff > 1e-6 || diff < -1e-6 {
		t.Fatalf("total = %v, want %v", c.VolumeUSDT, want)
	}
}

func TestFindClustersNeedsMinLevelsAndTotal(t *testing.T) {
	bids := map[float64]float64{0.999: 3000, 0.998: 3000}
	if got := FindClusters(Bid, bids, 1, 100, 1, clusterCfg()); len(got) != 0 {
		t.Fatalf("two levels are not a cluster: %+v", got)
	}
	bids[0.997] = 3000
	if got := FindClusters(Bid, bids, 1, 100, 1_000_000, clusterCfg()); len(got) != 0 {
		t.Fatalf("cluster below total threshold must be skipped: %+v", got)
	}
	got := FindClusters(Bid, bids, 1, 100, 5000, clusterCfg())
	if len(got) != 1 || got[0].PriceFrom != 0.997 || got[0].PriceTo != 0.999 {
		t.Fatalf("expected bid cluster 0.997-0.999, got %+v", got)
	}
}

func TestFindClustersSplitsOnGap(t *testing.T) {
	asks := map[float64]float64{
		100.00: 100, 100.05: 100, 100.10: 100,
		100.50: 100, 100.55: 100, 100.60: 100,
	}
	got := FindClusters(Ask, asks, 99.99, 100, 1, clusterCfg())
	if len(got) != 2 {
		t.Fatalf("gap wider than 20 bps must split, got %+v", got)
	}
}

func TestFindClustersLimitsGapByTicks(t *testing.T) {
	bids := map[float64]float64{85990.0: 100, 85980.0: 100, 85970.0: 100, 85999.9: 0.01, 85999.8: 0.01}
	cfg := clusterCfg()
	cfg.MaxGapTicks = 50
	if got := FindClusters(Bid, bids, 86000, 100, 1, cfg); len(got) != 0 {
		t.Fatalf("walls wider apart than 50 ticks must split, got %+v", got)
	}
	cfg.MaxGapTicks = 100
	if got := FindClusters(Bid, bids, 86000, 100, 1, cfg); len(got) != 1 {
		t.Fatalf("walls within 100 ticks must merge, got %+v", got)
	}

	asks := map[float64]float64{
		0.79000: 70000, 0.79038: 95, 0.79100: 200000, 0.79111: 59, 0.79114: 51, 0.79148: 180,
		0.79180: 2000, 0.79200: 200000, 0.79216: 43, 0.79300: 200000, 0.79371: 60, 0.79400: 259204,
	}
	got := FindClusters(Ask, asks, 0.78, 600, 1, cfg)
	if len(got) != 1 || got[0].PriceFrom != 0.79 || got[0].PriceTo != 0.794 || len(got[0].Levels) != 5 {
		t.Fatalf("ASTER ladder every 100 ticks must stay one cluster, got %+v", got)
	}
}
