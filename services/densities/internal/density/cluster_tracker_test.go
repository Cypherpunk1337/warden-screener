package density

import (
	"testing"

	"warden/services/densities/internal/orderbook"
)

func clusterDetector() *Detector {
	det := NewDetector(DetectorConfig{
		SmallRatio:        100,
		MediumRatio:       200,
		LargeRatio:        400,
		ExitFactor:        0.8,
		ContinuitySeconds: 10,
		Clusters: ClusterTrackerConfig{
			Cluster:  ClusterConfig{LevelRatio: 33, MaxGapBps: 20, MinLevels: 3, MaxDistance: 20},
			MaxShare: 0.5,
		},
	})
	det.SetBaseline("ASTERUSDT", 600)
	return det
}

func asterView(asks map[float64]float64) orderbook.BookView {
	return orderbook.BookView{
		Symbol:     "ASTERUSDT",
		BidLevels:  map[float64]float64{0.725: 100},
		AskLevels:  asks,
		BestBid:    orderbook.Level{Price: 0.725, Qty: 100},
		BestAsk:    orderbook.Level{Price: 0.726, Qty: 100},
		HasBestBid: true,
		HasBestAsk: true,
	}
}

func ladder() map[float64]float64 {
	return map[float64]float64{0.726: 100, 0.791: 200000, 0.792: 200000, 0.793: 200000, 0.794: 260000}
}

func TestScanClustersConfirmsAfterContinuity(t *testing.T) {
	det := clusterDetector()
	if ev := det.ScanClusters("ASTERUSDT", asterView(ladder()), "", 1_000); len(ev) != 0 {
		t.Fatalf("candidate must stay silent, got %+v", ev)
	}
	ev := det.ScanClusters("ASTERUSDT", asterView(ladder()), "", 12_000)
	if len(ev) != 1 || ev[0].EventType != Appeared || ev[0].Kind != KindCluster {
		t.Fatalf("expected cluster appearance, got %+v", ev)
	}
	c := ev[0]
	if c.PriceFrom != 0.791 || c.PriceTo != 0.794 || c.Price != 0.791 || len(c.Levels) != 4 || c.SizeClass != SizeLarge {
		t.Fatalf("unexpected cluster: %+v", c)
	}
	if c.Crossed1xAt != 1 {
		t.Fatalf("age must start at first sighting, got %v", c.Crossed1xAt)
	}
}

func TestScanClustersKeepsIDWhileRangeOverlaps(t *testing.T) {
	det := clusterDetector()
	det.ScanClusters("ASTERUSDT", asterView(ladder()), "", 1_000)
	first := det.ScanClusters("ASTERUSDT", asterView(ladder()), "", 12_000)[0].ClusterID

	shifted := ladder()
	delete(shifted, 0.791)
	shifted[0.795] = 200000
	ev := det.ScanClusters("ASTERUSDT", asterView(shifted), "", 17_000)
	if len(ev) != 1 || ev[0].EventType != Updated || ev[0].ClusterID != first || ev[0].PriceFrom != 0.792 {
		t.Fatalf("breathing cluster must keep its id, got %+v", ev)
	}

	gone := map[float64]float64{0.726: 100}
	ev = det.ScanClusters("ASTERUSDT", asterView(gone), "", 22_000)
	if len(ev) != 1 || ev[0].EventType != EventDisappeared || ev[0].ClusterID != first {
		t.Fatalf("expected disappearance, got %+v", ev)
	}
}

func TestScanClustersSkipsDominatedCluster(t *testing.T) {
	det := clusterDetector()
	asks := map[float64]float64{0.726: 100, 0.791: 30000, 0.792: 30000, 0.793: 5_000_000}
	det.ScanClusters("ASTERUSDT", asterView(asks), "", 1_000)
	if ev := det.ScanClusters("ASTERUSDT", asterView(asks), "", 12_000); len(ev) != 0 {
		t.Fatalf("one level holding most of the volume is a density, not a cluster: %+v", ev)
	}
}

func TestRestoredClusterKeepsIDAndAge(t *testing.T) {
	det := clusterDetector()
	det.RestoreClusters([]TrackedCluster{{
		ID: "saved", Symbol: "ASTERUSDT", Side: Ask, PriceFrom: 0.791, PriceTo: 0.794,
		State: Confirmed, FirstSeen: 500, ConfirmAt: 500,
	}})
	ev := det.ScanClusters("ASTERUSDT", asterView(ladder()), "", 1_000)
	if len(ev) != 1 || ev[0].ClusterID != "saved" || ev[0].Crossed1xAt != 500 || ev[0].EventType != Updated {
		t.Fatalf("restored cluster must continue with its id and age, got %+v", ev)
	}
}

func TestClusterAgeStartsAtOldestDensityInside(t *testing.T) {
	det := clusterDetector()
	det.trackedBySymbol["ASTERUSDT"] = map[string]*TrackedDensity{
		"wall":  {Symbol: "ASTERUSDT", Side: Ask, Price: 0.794, State: Confirmed, CrossedAt: [10]float64{300}},
		"other": {Symbol: "ASTERUSDT", Side: Bid, Price: 0.792, State: Confirmed, CrossedAt: [10]float64{100}},
	}
	det.ScanClusters("ASTERUSDT", asterView(ladder()), "", 1_000_000)
	ev := det.ScanClusters("ASTERUSDT", asterView(ladder()), "", 1_012_000)
	if len(ev) != 1 || ev[0].Crossed1xAt != 300 {
		t.Fatalf("cluster must be as old as the oldest density inside it, got %+v", ev)
	}
}

func TestStaticClusterReportsOlderAge(t *testing.T) {
	det := clusterDetector()
	det.RestoreClusters([]TrackedCluster{{
		ID: "saved", Symbol: "ASTERUSDT", Side: Ask, PriceFrom: 0.791, PriceTo: 0.794,
		State: Confirmed, FirstSeen: 900, ConfirmAt: 900,
	}})
	det.ScanClusters("ASTERUSDT", asterView(ladder()), "", 1_000_000)
	det.trackedBySymbol["ASTERUSDT"] = map[string]*TrackedDensity{
		"wall": {Symbol: "ASTERUSDT", Side: Ask, Price: 0.792, State: Confirmed, CrossedAt: [10]float64{300}},
	}
	ev := det.ScanClusters("ASTERUSDT", asterView(ladder()), "", 1_005_000)
	if len(ev) != 1 || ev[0].EventType != Updated || ev[0].Crossed1xAt != 300 {
		t.Fatalf("unchanged cluster must still report its older age, got %+v", ev)
	}
}
