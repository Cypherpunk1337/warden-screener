package density

import (
	"testing"

	"warden/services/densities/internal/orderbook"
)

func legacyDetector() *Detector {
	det := NewDetector(DetectorConfig{
		MinNotional:       10_000,
		SmallRatio:        100,
		MediumRatio:       200,
		LargeRatio:        400,
		ExitFactor:        0.8,
		LegacyMinVolume:   100_000,
		LegacySymbolsMins: map[string]float64{"BTC": 5_000_000},
	})
	det.SetBaseline("KAVAUSDT", 5_000)
	det.SetBaseline("APEUSDT", 97)
	det.SetBaseline("BTCUSDT", 5_000)
	return det
}

func bidView(symbol string, levels map[float64]float64) orderbook.BookView {
	return orderbook.BookView{
		Symbol:     symbol,
		BidLevels:  levels,
		AskLevels:  map[float64]float64{1001: 1},
		BestBid:    orderbook.Level{Price: 1000, Qty: 1},
		BestAsk:    orderbook.Level{Price: 1001, Qty: 1},
		HasBestBid: true,
		HasBestAsk: true,
	}
}

func trackedAt(det *Detector, symbol string, side Side, price float64) *TrackedDensity {
	return det.tracked[densityKey(symbol, side, price)]
}

func TestLegacyFloorTracksLiquidWallsOutsideV2(t *testing.T) {
	det := legacyDetector()
	det.ScanBook("KAVAUSDT", bidView("KAVAUSDT", map[float64]float64{990: 150}), "KAVA", 1_000)
	td := trackedAt(det, "KAVAUSDT", Bid, 990)
	if td == nil {
		t.Fatalf("148.5k wall must be tracked by the legacy floor")
	}
	if td.InV2 || td.SizeClass != "" || td.BaseSize != 100_000 {
		t.Fatalf("legacy-only wall must have no v2 class and legacy base, got %+v", td)
	}
}

func TestV2ThinWallsKeepLegacyBase(t *testing.T) {
	det := legacyDetector()
	det.ScanBook("APEUSDT", bidView("APEUSDT", map[float64]float64{990: 45}), "APE", 1_000)
	td := trackedAt(det, "APEUSDT", Bid, 990)
	if td == nil || !td.InV2 || td.SizeClass != SizeLarge || td.BaseSize != 100_000 {
		t.Fatalf("44.5k wall on a thin book is a large v2 density below the legacy base, got %+v", td)
	}
}

func TestLegacySymbolMinsRaiseTheFloor(t *testing.T) {
	det := legacyDetector()
	det.ScanBook("BTCUSDT", bidView("BTCUSDT", map[float64]float64{990: 300}), "BTC", 1_000)
	if td := trackedAt(det, "BTCUSDT", Bid, 990); td != nil {
		t.Fatalf("297k on BTC is below both v2 (500k) and BTC legacy base (5M), got %+v", td)
	}
	det.ScanBook("BTCUSDT", bidView("BTCUSDT", map[float64]float64{990: 600}), "BTC", 2_000)
	td := trackedAt(det, "BTCUSDT", Bid, 990)
	if td == nil || !td.InV2 || td.BaseSize != 5_000_000 {
		t.Fatalf("594k on BTC is a v2 density with BTC legacy base, got %+v", td)
	}
}

func TestWallLeavingV2StaysForLegacy(t *testing.T) {
	det := NewDetector(DetectorConfig{MinNotional: 10_000, SmallRatio: 100, MediumRatio: 200, LargeRatio: 400, ExitFactor: 0.8, LegacyMinVolume: 100_000})
	det.SetBaseline("XUSDT", 2_000)
	det.ScanBook("XUSDT", bidView("XUSDT", map[float64]float64{990: 250}), "X", 1_000)
	td := trackedAt(det, "XUSDT", Bid, 990)
	if td == nil || !td.InV2 {
		t.Fatalf("247.5k with v2 enter 200k must be in v2, got %+v", td)
	}
	td.State = Confirmed
	det.ApplyDiff("XUSDT", orderbook.BookDelta{Bids: []orderbook.Level{{Price: 990, Qty: 180}}}, "X", 2_000, 1000.5)
	if !td.InV2 || td.SizeClass == "" {
		t.Fatalf("178k is above v2 exit 160k, must stay in v2, got %+v", td)
	}
	events := det.ApplyDiff("XUSDT", orderbook.BookDelta{Bids: []orderbook.Level{{Price: 990, Qty: 120}}}, "X", 3_000, 1000.5)
	if td.InV2 || td.SizeClass != "" {
		t.Fatalf("118.8k is below v2 exit, must leave v2, got %+v", td)
	}
	if trackedAt(det, "XUSDT", Bid, 990) == nil {
		t.Fatalf("118.8k is above legacy base 100k, must stay tracked")
	}
	if len(events) != 1 || events[0].EventType != Updated || events[0].SizeClass != "" {
		t.Fatalf("leaving v2 must publish an update with empty class, got %+v", events)
	}
	det.ApplyDiff("XUSDT", orderbook.BookDelta{Bids: []orderbook.Level{{Price: 990, Qty: 90}}}, "X", 4_000, 1000.5)
	if trackedAt(det, "XUSDT", Bid, 990) == nil {
		t.Fatalf("89k is above legacy exit 80k, must stay tracked")
	}
	det.ApplyDiff("XUSDT", orderbook.BookDelta{Bids: []orderbook.Level{{Price: 990, Qty: 75}}}, "X", 5_000, 1000.5)
	if trackedAt(det, "XUSDT", Bid, 990) != nil {
		t.Fatalf("74k is below legacy exit, must be dropped")
	}
}

func throttledDetector() (*Detector, *TrackedDensity) {
	det := NewDetector(DetectorConfig{MinNotional: 10_000, SmallRatio: 100, MediumRatio: 200, LargeRatio: 400, ExitFactor: 0.8, LegacyMinVolume: 100_000, UpdateMinChangePct: 2})
	det.SetBaseline("YUSDT", 100_000)
	det.ScanBook("YUSDT", bidView("YUSDT", map[float64]float64{1000: 200}), "Y", 1_000)
	td := trackedAt(det, "YUSDT", Bid, 1000)
	td.State = Confirmed
	td.publishedVolumeUSDT = td.VolumeUSDT
	return det, td
}

func TestSmallVolumeChangesAreNotPublished(t *testing.T) {
	det, _ := throttledDetector()
	if ev := det.ApplyDiff("YUSDT", orderbook.BookDelta{Bids: []orderbook.Level{{Price: 1000, Qty: 201}}}, "Y", 2_000, 1000.5); len(ev) != 0 {
		t.Fatalf("0.5%% change must not publish, got %+v", ev)
	}
	if ev := det.ApplyDiff("YUSDT", orderbook.BookDelta{Bids: []orderbook.Level{{Price: 1000, Qty: 203}}}, "Y", 3_000, 1000.5); len(ev) != 0 {
		t.Fatalf("1.5%% drift from last published must not publish, got %+v", ev)
	}
	ev := det.ApplyDiff("YUSDT", orderbook.BookDelta{Bids: []orderbook.Level{{Price: 1000, Qty: 205}}}, "Y", 4_000, 1000.5)
	if len(ev) != 1 || ev[0].EventType != Updated || ev[0].VolumeUSDT != 205_000 {
		t.Fatalf("2.5%% drift from last published must publish, got %+v", ev)
	}
}

func TestLegacyThresholdCrossingIsAlwaysPublished(t *testing.T) {
	det := NewDetector(DetectorConfig{MinNotional: 10_000, SmallRatio: 100, MediumRatio: 200, LargeRatio: 400, ExitFactor: 0.8, LegacyMinVolume: 100_000, UpdateMinChangePct: 5})
	det.SetBaseline("ZUSDT", 5_000_000)
	det.ScanBook("ZUSDT", bidView("ZUSDT", map[float64]float64{1000: 101}), "Z", 1_000)
	td := trackedAt(det, "ZUSDT", Bid, 1000)
	td.State = Confirmed
	td.publishedVolumeUSDT = td.VolumeUSDT
	ev := det.ApplyDiff("ZUSDT", orderbook.BookDelta{Bids: []orderbook.Level{{Price: 1000, Qty: 99}}}, "Z", 2_000, 1000.5)
	if len(ev) != 1 || ev[0].VolumeUSDT != 99_000 {
		t.Fatalf("dropping below the legacy base must publish even under the change threshold, got %+v", ev)
	}
	if trackedAt(det, "ZUSDT", Bid, 1000) == nil {
		t.Fatal("99k is above legacy exit, must stay tracked")
	}
}

func TestLegacyDisabledKeepsPureV2(t *testing.T) {
	det := NewDetector(DetectorConfig{MinNotional: 10_000, SmallRatio: 100, MediumRatio: 200, LargeRatio: 400, ExitFactor: 0.8})
	det.SetBaseline("KAVAUSDT", 5_000)
	det.ScanBook("KAVAUSDT", bidView("KAVAUSDT", map[float64]float64{990: 150}), "KAVA", 1_000)
	if td := trackedAt(det, "KAVAUSDT", Bid, 990); td != nil {
		t.Fatalf("without legacy floor 148.5k on KAVA must not be tracked, got %+v", td)
	}
}

func TestRestoredStaleBaseSizeIsRepublished(t *testing.T) {
	det := legacyDetector()
	det.Restore([]TrackedDensity{{
		Symbol: "KAVAUSDT", Price: 990, VolumeUSDT: 148_500, Side: Bid, State: Confirmed,
		BaseSize: 46_479, CrossedAt: [10]float64{900}, LastSeen: 900,
	}})
	events := det.ScanBook("KAVAUSDT", bidView("KAVAUSDT", map[float64]float64{990: 150}), "KAVA", 1_000)
	var updated *DensityEvent
	for i := range events {
		if events[i].EventType == Updated && events[i].Price == 990 {
			updated = &events[i]
		}
	}
	if updated == nil || updated.BaseSize != 100_000 {
		t.Fatalf("restored density with a stale base must be republished with the current legacy base, got %+v", events)
	}
}

func TestLegacyBaseSizeForRestore(t *testing.T) {
	det := legacyDetector()
	if got := det.LegacyBaseSize("BTC"); got != 5_000_000 {
		t.Fatalf("BTC base = %v", got)
	}
	if got := det.LegacyBaseSize("KAVA"); got != 100_000 {
		t.Fatalf("default base = %v", got)
	}
	off := NewDetector(DetectorConfig{MinNotional: 10_000, SmallRatio: 100})
	if got := off.LegacyBaseSize("BTC"); got != 0 {
		t.Fatalf("disabled legacy base = %v", got)
	}
}
