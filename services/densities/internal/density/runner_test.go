package density

import (
	"context"
	"testing"

	"warden/services/densities/internal/orderbook"
)

type testBookViewManager struct {
	viewCalls int
	view      orderbook.BookView
}

func (m *testBookViewManager) WithBook(symbol string, fn func(orderbook.BookView)) bool {
	m.viewCalls++
	fn(m.view)
	return true
}

func TestRunnerOnBookDeltaUsesBookViewForBootstrap(t *testing.T) {
	manager := &testBookViewManager{
		view: orderbook.BookView{
			Symbol:     "BTCUSDT",
			BidLevels:  map[float64]float64{100: 1},
			AskLevels:  map[float64]float64{101: 1},
			BestBid:    orderbook.Level{Price: 100, Qty: 1},
			BestAsk:    orderbook.Level{Price: 101, Qty: 1},
			HasBestBid: true,
			HasBestAsk: true,
		},
	}

	runner := NewRunner(
		context.Background(),
		NewDetector(DetectorConfig{MinNotional: 1_000}),
		manager,
		nil,
		nil,
		"binance",
		"spot",
		nil,
	)
	runner.SetBaseAsset("BTCUSDT", "")

	runner.OnBookDelta(orderbook.BookDelta{
		Symbol:         "BTCUSDT",
		ExchangeTimeMs: 1_000,
		Bootstrap:      true,
	})

	if manager.viewCalls != 1 {
		t.Fatalf("expected WithBook to be called once, got %d", manager.viewCalls)
	}
}

func TestRunnerOnBookDeltaUsesDirectBookView(t *testing.T) {
	manager := &testBookViewManager{
		view: orderbook.BookView{
			Symbol:     "BTCUSDT",
			BidLevels:  map[float64]float64{100: 1},
			AskLevels:  map[float64]float64{101: 1},
			BestBid:    orderbook.Level{Price: 100, Qty: 1},
			BestAsk:    orderbook.Level{Price: 101, Qty: 1},
			HasBestBid: true,
			HasBestAsk: true,
		},
	}

	runner := NewRunner(
		context.Background(),
		NewDetector(DetectorConfig{MinNotional: 1_000}),
		manager,
		nil,
		nil,
		"binance",
		"spot",
		nil,
	)
	runner.SetBaseAsset("BTCUSDT", "")

	runner.OnBookDelta(orderbook.BookDelta{
		Symbol:         "BTCUSDT",
		ExchangeTimeMs: 1_000,
		Bids:           []orderbook.Level{{Price: 100, Qty: 1}},
	})

	if manager.viewCalls != 1 {
		t.Fatalf("expected WithBook to be called once, got %d", manager.viewCalls)
	}
}

func TestRunnerCheckApproachEdgeTrigger(t *testing.T) {
	det := NewDetector(DetectorConfig{MinNotional: 1_000})
	det.Restore([]TrackedDensity{{
		Symbol:     "BTCUSDT",
		Price:      100,
		VolumeUSDT: 5_000,
		Side:       Bid,
		State:      Confirmed,
		BaseSize:   1_000,
	}})

	runner := NewRunner(
		context.Background(),
		det,
		&testBookViewManager{},
		nil,
		nil,
		"binance",
		"spot",
		nil,
	)
	runner.SetApproachThresholds(1.0, 1.5)

	if evs := runner.checkApproach("BTCUSDT", 110, false); len(evs) != 0 {
		t.Fatalf("expected no approach when far away, got %d", len(evs))
	}

	evs := runner.checkApproach("BTCUSDT", 100.5, false)
	if len(evs) != 1 || evs[0].EventType != Approach {
		t.Fatalf("expected one approach event on entering band, got %v", evs)
	}

	if evs := runner.checkApproach("BTCUSDT", 100.6, false); len(evs) != 0 {
		t.Fatalf("expected no re-fire while armed, got %d", len(evs))
	}

	if evs := runner.checkApproach("BTCUSDT", 102, false); len(evs) != 0 {
		t.Fatalf("expected no event on re-arm, got %d", len(evs))
	}

	evs = runner.checkApproach("BTCUSDT", 100.5, false)
	if len(evs) != 1 || evs[0].EventType != Approach {
		t.Fatalf("expected re-approach event after re-arm, got %v", evs)
	}
}

func TestRunnerCheckApproachBootstrapArmsSilently(t *testing.T) {
	det := NewDetector(DetectorConfig{MinNotional: 1_000})
	det.Restore([]TrackedDensity{{
		Symbol:     "BTCUSDT",
		Price:      100,
		VolumeUSDT: 5_000,
		Side:       Bid,
		State:      Confirmed,
		BaseSize:   1_000,
	}})

	runner := NewRunner(
		context.Background(),
		det,
		&testBookViewManager{},
		nil,
		nil,
		"binance",
		"spot",
		nil,
	)
	runner.SetApproachThresholds(1.0, 1.5)

	if evs := runner.checkApproach("BTCUSDT", 100.5, true); len(evs) != 0 {
		t.Fatalf("expected no event when arming on bootstrap, got %d", len(evs))
	}

	if evs := runner.checkApproach("BTCUSDT", 100.5, false); len(evs) != 0 {
		t.Fatalf("expected no fire after silent bootstrap arm, got %d", len(evs))
	}

	if evs := runner.checkApproach("BTCUSDT", 102, false); len(evs) != 0 {
		t.Fatalf("expected no event on re-arm, got %d", len(evs))
	}

	evs := runner.checkApproach("BTCUSDT", 100.5, false)
	if len(evs) != 1 || evs[0].EventType != Approach {
		t.Fatalf("expected approach after leaving and re-entering band, got %v", evs)
	}
}

func TestRunnerCheckApproachDisabledWhenRearmNotAboveEnter(t *testing.T) {
	det := NewDetector(DetectorConfig{MinNotional: 1_000})
	det.Restore([]TrackedDensity{{
		Symbol:     "BTCUSDT",
		Price:      100,
		VolumeUSDT: 5_000,
		Side:       Bid,
		State:      Confirmed,
		BaseSize:   1_000,
	}})

	runner := NewRunner(
		context.Background(),
		det,
		&testBookViewManager{},
		nil,
		nil,
		"binance",
		"spot",
		nil,
	)
	runner.SetApproachThresholds(1.0, 0.5)

	if evs := runner.checkApproach("BTCUSDT", 100.5, false); len(evs) != 0 {
		t.Fatalf("expected approach disabled when rearm <= enter, got %d", len(evs))
	}
}

func TestRunnerKeepsBaselineAcrossReconnect(t *testing.T) {
	manager := &testBookViewManager{
		view: orderbook.BookView{
			Symbol:     "BTCUSDT",
			BidLevels:  map[float64]float64{100: 1},
			AskLevels:  map[float64]float64{101: 1},
			BestBid:    orderbook.Level{Price: 100, Qty: 1},
			BestAsk:    orderbook.Level{Price: 101, Qty: 1},
			HasBestBid: true,
			HasBestAsk: true,
		},
	}
	det := NewDetector(DetectorConfig{SmallRatio: 100, MediumRatio: 200, LargeRatio: 400, ExitFactor: 1})
	runner := NewRunner(context.Background(), det, manager, nil, nil, "binance", "futures", nil)
	runner.SetBaselineParams(4, 0, 300)

	runner.OnBookDelta(orderbook.BookDelta{Symbol: "BTCUSDT", ExchangeTimeMs: 1_000, Bootstrap: true})
	first := det.baselines["BTCUSDT"]
	if first <= 0 {
		t.Fatal("expected baseline after first bootstrap")
	}

	manager.view.BidLevels = map[float64]float64{100: 50}
	manager.view.AskLevels = map[float64]float64{101: 50}
	runner.OnBookDelta(orderbook.BookDelta{Symbol: "BTCUSDT", ExchangeTimeMs: 60_000, Bootstrap: true})
	if det.baselines["BTCUSDT"] != first {
		t.Fatalf("reconnect before interval must keep baseline %v, got %v", first, det.baselines["BTCUSDT"])
	}

	runner.OnBookDelta(orderbook.BookDelta{Symbol: "BTCUSDT", ExchangeTimeMs: 302_000})
	if det.baselines["BTCUSDT"] == first {
		t.Fatal("baseline must refresh after the interval")
	}
}
