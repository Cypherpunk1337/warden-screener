package density

import (
	"math"
	"testing"

	"warden/services/densities/internal/orderbook"
)

func bookView(bids, asks map[float64]float64, bestBid, bestAsk float64) orderbook.BookView {
	return orderbook.BookView{
		Symbol:     "BTCUSDT",
		BidLevels:  bids,
		AskLevels:  asks,
		BestBid:    orderbook.Level{Price: bestBid, Qty: bids[bestBid]},
		BestAsk:    orderbook.Level{Price: bestAsk, Qty: asks[bestAsk]},
		HasBestBid: true,
		HasBestAsk: true,
	}
}

func TestComputeAvgLevelAveragesSidesInsideRange(t *testing.T) {
	view := bookView(
		map[float64]float64{99: 10, 98: 30, 50: 1000},
		map[float64]float64{101: 10, 102: 30, 200: 1000},
		99, 101,
	)
	avg, ok := ComputeAvgLevel(view, 4, 0)
	if !ok {
		t.Fatal("expected baseline")
	}
	bid := (99*10 + 98*30) / 2.0
	ask := (101*10 + 102*30) / 2.0
	want := (bid + ask) / 2
	if math.Abs(avg-want) > 1e-9 {
		t.Fatalf("avg = %v, want %v", avg, want)
	}
}

func TestComputeAvgLevelDropsDust(t *testing.T) {
	bids := map[float64]float64{99: 100}
	asks := map[float64]float64{101: 100}
	for i := 0; i < 50; i++ {
		bids[98-float64(i)*0.01] = 0.001
		asks[102+float64(i)*0.01] = 0.001
	}
	withDust, _ := ComputeAvgLevel(bookView(bids, asks, 99, 101), 4, 0)
	noDust, _ := ComputeAvgLevel(bookView(bids, asks, 99, 101), 4, 0.001)
	if noDust <= withDust*10 {
		t.Fatalf("dust cut should raise the average: with dust %v, without %v", withDust, noDust)
	}
	if math.Abs(noDust-10000) > 1e-6 {
		t.Fatalf("avg without dust = %v, want 10000", noDust)
	}
}

func TestComputeAvgLevelNeedsBothSides(t *testing.T) {
	view := bookView(map[float64]float64{99: 1}, map[float64]float64{}, 99, 0)
	view.HasBestAsk = false
	if _, ok := ComputeAvgLevel(view, 4, 0); ok {
		t.Fatal("expected no baseline without asks")
	}
}

func classDetector() *Detector {
	return NewDetector(DetectorConfig{
		MinNotional:       0,
		SmallRatio:        100,
		MediumRatio:       200,
		LargeRatio:        400,
		ExitFactor:        0.8,
		ContinuitySeconds: 1,
	})
}

func TestDetectorClassifiesByRatio(t *testing.T) {
	det := classDetector()
	det.SetBaseline("BTCUSDT", 10)
	view := orderbook.BookView{
		Symbol:    "BTCUSDT",
		BidLevels: map[float64]float64{1: 1500, 2: 1100, 4: 1100, 5: 10},
	}
	det.ScanBook("BTCUSDT", view, "", 1_000)
	events := det.ScanBook("BTCUSDT", view, "", 2_000)
	got := map[float64]SizeClass{}
	for _, ev := range events {
		got[ev.Price] = ev.SizeClass
	}
	want := map[float64]SizeClass{1: SizeSmall, 2: SizeMedium, 4: SizeLarge}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for price, class := range want {
		if got[price] != class {
			t.Fatalf("price %v class %q, want %q", price, got[price], class)
		}
	}
	for _, ev := range events {
		if ev.AvgLevelUSDT != 10 || ev.BaseSize != 0 {
			t.Fatalf("unexpected avg/base in event: %+v", ev)
		}
	}
}

func TestDetectorHysteresisKeepsDensityAboveExit(t *testing.T) {
	det := classDetector()
	det.SetBaseline("BTCUSDT", 10)
	view := orderbook.BookView{Symbol: "BTCUSDT", BidLevels: map[float64]float64{1: 1200}}
	det.ScanBook("BTCUSDT", view, "", 1_000)
	det.ScanBook("BTCUSDT", view, "", 2_000)

	shrink := orderbook.BookDelta{Symbol: "BTCUSDT", Bids: []orderbook.Level{{Price: 1, Qty: 850}}}
	events := det.ApplyDiff("BTCUSDT", shrink, "", 3_000, 0)
	for _, ev := range events {
		if ev.EventType == EventDisappeared {
			t.Fatal("density above exit threshold must stay")
		}
	}
	if len(det.GetConfirmedForSymbol("BTCUSDT")) != 1 {
		t.Fatal("expected density to stay confirmed")
	}

	drop := orderbook.BookDelta{Symbol: "BTCUSDT", Bids: []orderbook.Level{{Price: 1, Qty: 700}}}
	events = det.ApplyDiff("BTCUSDT", drop, "", 4_000, 0)
	if len(events) != 1 || events[0].EventType != EventDisappeared {
		t.Fatalf("expected disappearance below exit threshold, got %+v", events)
	}
}

func TestDetectorNewLevelNeedsEnterThreshold(t *testing.T) {
	det := classDetector()
	det.SetBaseline("BTCUSDT", 10)
	delta := orderbook.BookDelta{Symbol: "BTCUSDT", Bids: []orderbook.Level{{Price: 1, Qty: 900}}}
	det.ApplyDiff("BTCUSDT", delta, "", 1_000, 0)
	if len(det.tracked) != 0 {
		t.Fatal("level between exit and enter thresholds must not start tracking")
	}
}

func TestDetectorSkipsSymbolWithoutBaseline(t *testing.T) {
	det := classDetector()
	view := orderbook.BookView{Symbol: "BTCUSDT", BidLevels: map[float64]float64{1: 1_000_000}}
	if events := det.ScanBook("BTCUSDT", view, "", 1_000); len(events) != 0 || len(det.tracked) != 0 {
		t.Fatal("no baseline means no detection")
	}
}

func TestDetectorMinNotionalFloor(t *testing.T) {
	det := NewDetector(DetectorConfig{MinNotional: 5_000, SmallRatio: 100, MediumRatio: 200, LargeRatio: 400, ExitFactor: 1})
	det.SetBaseline("BTCUSDT", 10)
	delta := orderbook.BookDelta{Symbol: "BTCUSDT", Bids: []orderbook.Level{{Price: 1, Qty: 4_000}}}
	det.ApplyDiff("BTCUSDT", delta, "", 1_000, 0)
	if len(det.tracked) != 0 {
		t.Fatal("level below dollar floor must not be tracked")
	}
}

func TestDetectorClassChangeEmitsUpdate(t *testing.T) {
	det := classDetector()
	det.SetBaseline("BTCUSDT", 10)
	view := orderbook.BookView{Symbol: "BTCUSDT", BidLevels: map[float64]float64{1: 2500}}
	det.ScanBook("BTCUSDT", view, "", 1_000)
	det.ScanBook("BTCUSDT", view, "", 2_000)

	det.SetBaseline("BTCUSDT", 20)
	events := det.ScanBook("BTCUSDT", view, "", 3_000)
	if len(events) != 1 || events[0].EventType != Updated || events[0].SizeClass != SizeSmall {
		t.Fatalf("expected update with class small after baseline rise, got %+v", events)
	}
}
