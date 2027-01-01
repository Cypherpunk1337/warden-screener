package density

import (
	"testing"

	"warden/services/densities/internal/orderbook"
)

func TestDetectorRestoreIndexesBySymbol(t *testing.T) {
	det := NewDetector(DetectorConfig{})

	det.Restore([]TrackedDensity{
		{Symbol: "BTCUSDT", Side: Bid, Price: 100, State: Confirmed},
		{Symbol: "ETHUSDT", Side: Ask, Price: 200, State: Candidate},
	})

	if got := len(det.tracked); got != 2 {
		t.Fatalf("expected 2 tracked entries, got %d", got)
	}
	if got := len(det.trackedBySymbol); got != 2 {
		t.Fatalf("expected 2 symbol buckets, got %d", got)
	}
	if got := len(det.trackedBySymbol["BTCUSDT"]); got != 1 {
		t.Fatalf("expected BTCUSDT bucket size 1, got %d", got)
	}

	confirmed := det.GetConfirmedForSymbol("BTCUSDT")
	if len(confirmed) != 1 {
		t.Fatalf("expected 1 confirmed BTCUSDT density, got %d", len(confirmed))
	}
	if confirmed[0].Symbol != "BTCUSDT" {
		t.Fatalf("expected confirmed symbol BTCUSDT, got %s", confirmed[0].Symbol)
	}

	if got := det.GetConfirmedForSymbol("ETHUSDT"); len(got) != 0 {
		t.Fatalf("expected no confirmed ETHUSDT densities, got %d", len(got))
	}
}

func TestDetectorScanCleanupUsesOnlyCurrentSymbolBucket(t *testing.T) {
	det := NewDetector(DetectorConfig{MinNotional: 100})
	det.SetBaseline("BTCUSDT", 1)

	det.Restore([]TrackedDensity{
		{Symbol: "BTCUSDT", Side: Bid, Price: 100, State: Confirmed},
		{Symbol: "ETHUSDT", Side: Ask, Price: 200, State: Confirmed},
	})

	events := det.ScanBook("BTCUSDT", orderbook.BookView{}, "", 1_000)

	if len(events) != 1 {
		t.Fatalf("expected 1 disappearance event, got %d", len(events))
	}
	if events[0].Symbol != "BTCUSDT" {
		t.Fatalf("expected BTCUSDT disappearance, got %s", events[0].Symbol)
	}

	if got := len(det.tracked); got != 1 {
		t.Fatalf("expected 1 tracked entry after BTCUSDT cleanup, got %d", got)
	}
	if got := len(det.trackedBySymbol["ETHUSDT"]); got != 1 {
		t.Fatalf("expected ETHUSDT bucket to remain intact, got %d", got)
	}
	if _, ok := det.trackedBySymbol["BTCUSDT"]; ok {
		t.Fatal("expected BTCUSDT bucket to be removed")
	}
}

func TestDetectorRemoveSymbolClearsOnlyTargetBucket(t *testing.T) {
	det := NewDetector(DetectorConfig{})

	det.Restore([]TrackedDensity{
		{Symbol: "BTCUSDT", Side: Bid, Price: 100, State: Confirmed},
		{Symbol: "BTCUSDT", Side: Ask, Price: 101, State: Candidate},
		{Symbol: "ETHUSDT", Side: Bid, Price: 200, State: Confirmed},
	})

	events := det.RemoveSymbol("BTCUSDT")

	if len(events) != 1 {
		t.Fatalf("expected 1 disappearance event for confirmed BTCUSDT density, got %d", len(events))
	}
	if events[0].Symbol != "BTCUSDT" {
		t.Fatalf("expected BTCUSDT disappearance, got %s", events[0].Symbol)
	}

	if got := len(det.tracked); got != 1 {
		t.Fatalf("expected 1 tracked entry remaining, got %d", got)
	}
	if _, ok := det.trackedBySymbol["BTCUSDT"]; ok {
		t.Fatal("expected BTCUSDT bucket to be removed")
	}
	if got := len(det.trackedBySymbol["ETHUSDT"]); got != 1 {
		t.Fatalf("expected ETHUSDT bucket size 1, got %d", got)
	}
}

func TestDetectorScanIndexesNewDensityBySymbol(t *testing.T) {
	det := NewDetector(DetectorConfig{
		MinNotional:       100,
		ContinuitySeconds: 1,
	})
	det.SetBaseline("BTCUSDT", 1)

	view := orderbook.BookView{
		Symbol:    "BTCUSDT",
		BidLevels: map[float64]float64{10: 20},
	}

	if events := det.ScanBook("BTCUSDT", view, "", 1_000); len(events) != 0 {
		t.Fatalf("expected no events on first scan, got %d", len(events))
	}

	if got := len(det.trackedBySymbol["BTCUSDT"]); got != 1 {
		t.Fatalf("expected BTCUSDT bucket size 1 after first scan, got %d", got)
	}

	events := det.ScanBook("BTCUSDT", view, "", 2_000)
	if len(events) != 1 {
		t.Fatalf("expected 1 appearance event on second scan, got %d", len(events))
	}
	if events[0].EventType != Appeared {
		t.Fatalf("expected appeared event, got %s", events[0].EventType)
	}

	confirmed := det.GetConfirmedForSymbol("BTCUSDT")
	if len(confirmed) != 1 {
		t.Fatalf("expected 1 confirmed BTCUSDT density, got %d", len(confirmed))
	}
}

func TestDetectorScanBookTracksAndConfirmsDensity(t *testing.T) {
	cfg := DetectorConfig{
		MinNotional:       100,
		ContinuitySeconds: 1,
	}

	det := NewDetector(cfg)
	det.SetBaseline("BTCUSDT", 1)
	view := orderbook.BookView{
		Symbol:    "BTCUSDT",
		BidLevels: map[float64]float64{10: 20},
	}

	if events := det.ScanBook("BTCUSDT", view, "", 1_000); len(events) != 0 {
		t.Fatalf("expected no events on first book scan, got %d", len(events))
	}

	events := det.ScanBook("BTCUSDT", view, "", 2_000)
	if len(events) != 1 {
		t.Fatalf("expected one appearance event, got %d", len(events))
	}
	if events[0].EventType != Appeared {
		t.Fatalf("expected appeared event, got %s", events[0].EventType)
	}
	if events[0].Price != 10 {
		t.Fatalf("expected event at price 10, got %f", events[0].Price)
	}
	if events[0].Side != Bid {
		t.Fatalf("expected bid event, got %s", events[0].Side)
	}
}

func TestDetectorApplyDiffConfirmsSilentCandidateOnLaterUpdate(t *testing.T) {
	det := NewDetector(DetectorConfig{
		MinNotional:       100,
		ContinuitySeconds: 1,
	})
	det.SetBaseline("BTCUSDT", 1)

	first := orderbook.BookDelta{
		Symbol: "BTCUSDT",
		Bids: []orderbook.Level{
			{Price: 10, Qty: 20},
		},
	}
	if events := det.ApplyDiff("BTCUSDT", first, "", 1_000, 0); len(events) != 0 {
		t.Fatalf("expected no events on first diff, got %d", len(events))
	}

	second := orderbook.BookDelta{
		Symbol: "BTCUSDT",
		Bids: []orderbook.Level{
			{Price: 9, Qty: 1},
		},
	}
	events := det.ApplyDiff("BTCUSDT", second, "", 2_500, 0)
	if len(events) != 1 {
		t.Fatalf("expected 1 appearance event on later unrelated update, got %d", len(events))
	}
	if events[0].EventType != Appeared {
		t.Fatalf("expected appeared event, got %s", events[0].EventType)
	}
	if events[0].Price != 10 {
		t.Fatalf("expected candidate at price 10 to confirm, got %f", events[0].Price)
	}
}

func TestDetectorApplyDiffRemovesConfirmedDensityOnZeroQty(t *testing.T) {
	det := NewDetector(DetectorConfig{MinNotional: 100})
	det.SetBaseline("BTCUSDT", 1)
	det.Restore([]TrackedDensity{
		{Symbol: "BTCUSDT", Side: Bid, Price: 10, VolumeUSDT: 200, State: Confirmed},
	})

	delta := orderbook.BookDelta{
		Symbol: "BTCUSDT",
		Bids: []orderbook.Level{
			{Price: 10, Qty: 0},
		},
	}
	events := det.ApplyDiff("BTCUSDT", delta, "", 2_000, 0)
	if len(events) != 1 {
		t.Fatalf("expected 1 disappeared event, got %d", len(events))
	}
	if events[0].EventType != EventDisappeared {
		t.Fatalf("expected disappeared event, got %s", events[0].EventType)
	}
	if got := det.GetConfirmedForSymbol("BTCUSDT"); len(got) != 0 {
		t.Fatalf("expected no confirmed densities after removal, got %d", len(got))
	}
}

func TestDetectorRecordTradeErosion(t *testing.T) {
	det := NewDetector(DetectorConfig{
		MinNotional:          1_000,
		ErosionEatenFraction: 0.5,
		ErosionWindowSeconds: 60,
	})
	det.Restore([]TrackedDensity{{
		Symbol:     "BTCUSDT",
		Price:      100,
		VolumeUSDT: 10_000,
		Side:       Bid,
		State:      Confirmed,
		BaseSize:   1_000,
	}})

	if ev := det.RecordTrade("BTCUSDT", Bid, 100, 3_000, 1_000); ev != nil {
		t.Fatalf("expected no erosion below threshold, got %v", ev)
	}

	ev := det.RecordTrade("BTCUSDT", Bid, 100, 3_000, 1_001)
	if ev == nil || ev.EventType != Erosion {
		t.Fatalf("expected erosion event at threshold, got %v", ev)
	}

	if ev := det.RecordTrade("BTCUSDT", Bid, 100, 3_000, 1_002); ev != nil {
		t.Fatalf("expected no re-fire while eroded, got %v", ev)
	}

	if ev := det.RecordTrade("BTCUSDT", Ask, 100, 9_000, 1_003); ev != nil {
		t.Fatalf("expected no erosion for opposite wall side, got %v", ev)
	}
}

func TestDetectorRecordTradeWindowEviction(t *testing.T) {
	det := NewDetector(DetectorConfig{
		MinNotional:          1_000,
		ErosionEatenFraction: 0.5,
		ErosionWindowSeconds: 60,
	})
	det.Restore([]TrackedDensity{{
		Symbol: "BTCUSDT", Price: 100, VolumeUSDT: 10_000, Side: Bid, State: Confirmed, BaseSize: 1_000,
	}})

	if ev := det.RecordTrade("BTCUSDT", Bid, 100, 4_000, 1_000); ev != nil {
		t.Fatalf("expected no erosion, got %v", ev)
	}
	if ev := det.RecordTrade("BTCUSDT", Bid, 100, 4_000, 1_061); ev != nil {
		t.Fatalf("expected no erosion after window reset, got %v", ev)
	}
	ev := det.RecordTrade("BTCUSDT", Bid, 100, 2_000, 1_062)
	if ev == nil || ev.EventType != Erosion {
		t.Fatalf("expected erosion in new window, got %v", ev)
	}
}

func TestDetectorRecordTradeDisabled(t *testing.T) {
	det := NewDetector(DetectorConfig{MinNotional: 1_000})
	det.Restore([]TrackedDensity{{
		Symbol: "BTCUSDT", Price: 100, VolumeUSDT: 10_000, Side: Bid, State: Confirmed, BaseSize: 1_000,
	}})
	if ev := det.RecordTrade("BTCUSDT", Bid, 100, 100_000, 1_000); ev != nil {
		t.Fatalf("expected erosion disabled when fraction unset, got %v", ev)
	}
}

func TestDetectorRecordTradeCrossesWindowBoundary(t *testing.T) {
	det := NewDetector(DetectorConfig{
		MinNotional:          1_000,
		ErosionEatenFraction: 0.5,
		ErosionWindowSeconds: 60,
	})
	det.Restore([]TrackedDensity{{
		Symbol: "BTCUSDT", Price: 100, VolumeUSDT: 10_000, Side: Bid, State: Confirmed, BaseSize: 1_000,
	}})

	if ev := det.RecordTrade("BTCUSDT", Bid, 100, 100, 1_000); ev != nil {
		t.Fatalf("expected no erosion, got %v", ev)
	}
	if ev := det.RecordTrade("BTCUSDT", Bid, 100, 3_000, 1_058); ev != nil {
		t.Fatalf("expected no erosion below threshold, got %v", ev)
	}
	ev := det.RecordTrade("BTCUSDT", Bid, 100, 3_000, 1_062)
	if ev == nil || ev.EventType != Erosion {
		t.Fatalf("expected erosion across window boundary, got %v", ev)
	}
}

func TestDetectorRecordTradeReArms(t *testing.T) {
	det := NewDetector(DetectorConfig{
		MinNotional:          1_000,
		ErosionEatenFraction: 0.5,
		ErosionWindowSeconds: 60,
	})
	det.Restore([]TrackedDensity{{
		Symbol: "BTCUSDT", Price: 100, VolumeUSDT: 10_000, Side: Bid, State: Confirmed, BaseSize: 1_000,
	}})

	if ev := det.RecordTrade("BTCUSDT", Bid, 100, 5_000, 1_000); ev == nil || ev.EventType != Erosion {
		t.Fatalf("expected first erosion, got %v", ev)
	}
	if ev := det.RecordTrade("BTCUSDT", Bid, 100, 1_000, 1_003); ev != nil {
		t.Fatalf("expected no re-fire while eroded, got %v", ev)
	}
	if ev := det.RecordTrade("BTCUSDT", Bid, 100, 1_000, 1_070); ev != nil {
		t.Fatalf("expected no erosion after sum decays, got %v", ev)
	}
	ev := det.RecordTrade("BTCUSDT", Bid, 100, 5_000, 1_071)
	if ev == nil || ev.EventType != Erosion {
		t.Fatalf("expected re-armed erosion, got %v", ev)
	}
}

func TestDetectorIgnoresWallsBeyondMaxDistance(t *testing.T) {
	det := NewDetector(DetectorConfig{MinNotional: 100, SmallRatio: 1, MaxDistancePercent: 20})
	det.SetBaseline("BTCUSDT", 1)
	view := orderbook.BookView{
		BidLevels:  map[float64]float64{99: 10, 50: 100},
		AskLevels:  map[float64]float64{101: 10, 300: 100},
		BestBid:    orderbook.Level{Price: 99, Qty: 10},
		BestAsk:    orderbook.Level{Price: 101, Qty: 10},
		HasBestBid: true,
		HasBestAsk: true,
	}
	det.ScanBook("BTCUSDT", view, "", 1_000)
	if _, far := det.tracked[densityKey("BTCUSDT", Bid, 50)]; far {
		t.Fatalf("bid 50%% away from price must not be tracked")
	}
	if _, far := det.tracked[densityKey("BTCUSDT", Ask, 300)]; far {
		t.Fatalf("ask 200%% away from price must not be tracked")
	}
	if len(det.tracked) != 2 {
		t.Fatalf("near levels must stay tracked, got %d", len(det.tracked))
	}
}

func TestDetectorApplyDiffDropsDensityLeavingMaxDistance(t *testing.T) {
	det := NewDetector(DetectorConfig{MinNotional: 100, SmallRatio: 1, MaxDistancePercent: 20})
	det.SetBaseline("BTCUSDT", 1)
	det.Restore([]TrackedDensity{{Symbol: "BTCUSDT", Side: Bid, Price: 90, VolumeUSDT: 900, State: Confirmed}})

	events := det.ApplyDiff("BTCUSDT", orderbook.BookDelta{Bids: []orderbook.Level{{Price: 90, Qty: 11}}}, "", 1_000, 100)
	if len(events) != 1 || events[0].EventType != Updated {
		t.Fatalf("density 10%% away must stay and update, got %+v", events)
	}
	events = det.ApplyDiff("BTCUSDT", orderbook.BookDelta{Bids: []orderbook.Level{{Price: 90, Qty: 12}}}, "", 2_000, 150)
	if len(events) != 1 || events[0].EventType != EventDisappeared {
		t.Fatalf("density 40%% away must disappear, got %+v", events)
	}
}
