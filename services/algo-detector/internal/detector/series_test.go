package detector

import (
	"math"
	"math/rand"
	"sort"
	"testing"
	"time"
)

func testConfig() SeriesConfig {
	return SeriesConfig{
		VolumeTolerance:      0.10,
		MaxCV:                0.10,
		MinPrints:            5,
		MinIntervalSec:       0.5,
		MaxIntervalSec:       30,
		MinPrintNotional:     500,
		FinishFactor:         2.5,
		MaxSkippedTicks:      2,
		StatsWindow:          20,
		MaxPrintsStored:      200,
		MaxCandidatesPerKey:  8,
		MaxIntervalDeviation: 0.25,
	}
}

func sellPrint(ts time.Time, notional float64) Print {
	return Print{Symbol: "PEPEUSDT", Side: "sell", Notional: notional, Qty: 1, Price: 1, Timestamp: ts}
}

func TestForeignPrintDoesNotBreakSeries(t *testing.T) {
	var detected, finished []Series
	d := NewSeriesDetector(testConfig(),
		func(s Series) { detected = append(detected, s) },
		nil,
		func(s Series) { finished = append(finished, s) },
	)

	base := time.Unix(1700000000, 0)
	const algoPrints = 30
	for i := range algoPrints {
		ts := base.Add(time.Duration(i) * 5 * time.Second)
		d.Add(sellPrint(ts, 1000))
		if i == 20 {
			d.Add(sellPrint(ts.Add(3080*time.Millisecond), 1005))
		}
	}
	d.Sweep(base.Add(10 * time.Minute))

	if len(detected) != 1 {
		t.Fatalf("expected one detected series, got %d", len(detected))
	}
	if len(finished) != 1 {
		t.Fatalf("expected one finished series, got %d", len(finished))
	}
	if finished[0].PrintsCount != algoPrints {
		t.Fatalf("expected %d prints, got %d", algoPrints, finished[0].PrintsCount)
	}
}

func TestConfirmedSeriesWinsOverFreshCandidate(t *testing.T) {
	var detected, finished []Series
	d := NewSeriesDetector(testConfig(),
		func(s Series) { detected = append(detected, s) },
		nil,
		func(s Series) { finished = append(finished, s) },
	)

	base := time.Unix(1700000000, 0)
	const algoPrints = 20
	ts := base
	for i := range algoPrints {
		d.Add(sellPrint(ts, 1000))
		if i == 10 {
			d.Add(sellPrint(ts.Add(2*time.Second), 1000.5))
		}
		if i%2 == 0 {
			ts = ts.Add(4900 * time.Millisecond)
		} else {
			ts = ts.Add(5100 * time.Millisecond)
		}
	}
	d.Sweep(base.Add(10 * time.Minute))

	if len(detected) != 1 {
		t.Fatalf("expected one detected series, got %d", len(detected))
	}
	if len(finished) != 1 {
		t.Fatalf("expected one finished series, got %d", len(finished))
	}
	if finished[0].PrintsCount != algoPrints {
		t.Fatalf("expected %d prints, got %d", algoPrints, finished[0].PrintsCount)
	}
}

func TestDetectedAtStaysAtConfirmingPrint(t *testing.T) {
	var detected, updated, finished []Series
	d := NewSeriesDetector(testConfig(),
		func(s Series) { detected = append(detected, s) },
		func(s Series) { updated = append(updated, s) },
		func(s Series) { finished = append(finished, s) },
	)

	base := time.Unix(1700000000, 0)
	for i := range 8 {
		d.Add(sellPrint(base.Add(time.Duration(i)*3*time.Second), 1000))
	}
	d.Sweep(base.Add(10 * time.Minute))

	confirmedAt := base.Add(4 * 3 * time.Second)
	if len(detected) != 1 || !detected[0].DetectedAt.Equal(confirmedAt) {
		t.Fatalf("expected detection at %s, got %+v", confirmedAt, detected)
	}
	for _, s := range append(updated, finished...) {
		if !s.DetectedAt.Equal(confirmedAt) {
			t.Fatalf("detected_at moved to %s after %d prints", s.DetectedAt, s.PrintsCount)
		}
	}
}

func TestAlgoInNoiseStaysOneSeries(t *testing.T) {
	const runs = 100
	const algoPrints = 60
	share := 0.0
	for seed := int64(1); seed <= runs; seed++ {
		rng := rand.New(rand.NewSource(seed))
		algo := make(map[int64]bool)
		var prints []Print

		base := time.Unix(1700000000, 0)
		offset := 5.0
		for range algoPrints {
			ts := base.Add(time.Duration(offset * float64(time.Second)))
			algo[ts.UnixNano()] = true
			prints = append(prints, sellPrint(ts, 1000*(1+rng.NormFloat64()*0.002)))
			offset += 5 * (1 + rng.NormFloat64()*0.05)
		}
		for noise := 0.0; noise < offset+30; {
			noise += rng.ExpFloat64() / 0.5
			notional := math.Exp(rng.NormFloat64()*1.2 + math.Log(1500))
			prints = append(prints, sellPrint(base.Add(time.Duration(noise*float64(time.Second))), notional))
		}
		sort.Slice(prints, func(i, j int) bool { return prints[i].Timestamp.Before(prints[j].Timestamp) })

		best := 0
		d := NewSeriesDetector(testConfig(), nil, nil, func(s Series) {
			own := 0
			for _, p := range s.Prints {
				if algo[p.Timestamp.UnixNano()] {
					own++
				}
			}
			best = max(best, own)
		})
		sweepAt := base
		for _, p := range prints {
			for sweepAt.Add(time.Second).Before(p.Timestamp) {
				sweepAt = sweepAt.Add(time.Second)
				d.Sweep(sweepAt)
			}
			d.Add(p)
		}
		d.Sweep(sweepAt.Add(10 * time.Minute))
		share += float64(best) / algoPrints
	}

	share /= runs
	t.Logf("algo prints in the main series: %.0f%%", share*100)
	if share < 0.85 {
		t.Fatalf("algo series fragmented: only %.0f%% of prints in the main series", share*100)
	}
}

func TestDetectsEvenSeries(t *testing.T) {
	var detected []Series
	d := NewSeriesDetector(testConfig(), func(s Series) { detected = append(detected, s) }, nil, nil)

	base := time.Unix(1700000000, 0)
	for i := range 5 {
		d.Add(Print{
			Symbol:    "IPUSDT",
			Side:      "buy",
			Notional:  10000 + float64(i%2)*200,
			Qty:       1,
			Price:     2,
			Timestamp: base.Add(time.Duration(i) * 3 * time.Second),
		})
	}

	if len(detected) != 1 {
		t.Fatalf("expected 1 detected series, got %d", len(detected))
	}
	if detected[0].PrintsCount != 5 {
		t.Fatalf("expected 5 prints, got %d", detected[0].PrintsCount)
	}
	if math.Abs(detected[0].IntervalSec-3) > 0.01 {
		t.Fatalf("expected interval 3s, got %f", detected[0].IntervalSec)
	}
}

func TestIgnoresUnevenIntervals(t *testing.T) {
	var detected []Series
	d := NewSeriesDetector(testConfig(), func(s Series) { detected = append(detected, s) }, nil, nil)

	base := time.Unix(1700000000, 0)
	offsets := []float64{0, 3, 7.5, 9, 14}
	for _, offset := range offsets {
		d.Add(Print{
			Symbol:    "IPUSDT",
			Side:      "buy",
			Notional:  10000,
			Qty:       1,
			Price:     2,
			Timestamp: base.Add(time.Duration(offset * float64(time.Second))),
		})
	}

	if len(detected) != 0 {
		t.Fatalf("expected no detection for uneven intervals, got %d", len(detected))
	}
}

func TestIgnoresUnevenVolumes(t *testing.T) {
	var detected []Series
	d := NewSeriesDetector(testConfig(), func(s Series) { detected = append(detected, s) }, nil, nil)

	base := time.Unix(1700000000, 0)
	notionals := []float64{10000, 10050, 14000, 9900, 10100}
	for i, notional := range notionals {
		d.Add(Print{
			Symbol:    "IPUSDT",
			Side:      "buy",
			Notional:  notional,
			Qty:       1,
			Price:     2,
			Timestamp: base.Add(time.Duration(i) * 3 * time.Second),
		})
	}

	if len(detected) != 0 {
		t.Fatalf("expected no detection for uneven volumes, got %d", len(detected))
	}
}

func TestSplitsSidesAndSymbols(t *testing.T) {
	var detected []Series
	d := NewSeriesDetector(testConfig(), func(s Series) { detected = append(detected, s) }, nil, nil)

	base := time.Unix(1700000000, 0)
	for i := range 5 {
		ts := base.Add(time.Duration(i) * 3 * time.Second)
		d.Add(Print{Symbol: "IPUSDT", Side: "buy", Notional: 10000, Qty: 1, Price: 2, Timestamp: ts})
		d.Add(Print{Symbol: "IPUSDT", Side: "sell", Notional: 10000, Qty: 1, Price: 2, Timestamp: ts})
		d.Add(Print{Symbol: "OPUSDT", Side: "buy", Notional: 10000, Qty: 1, Price: 2, Timestamp: ts})
	}

	if len(detected) != 3 {
		t.Fatalf("expected 3 independent series, got %d", len(detected))
	}
}

func TestUpdatesAndFinishes(t *testing.T) {
	var detected, updated, finished []Series
	d := NewSeriesDetector(testConfig(),
		func(s Series) { detected = append(detected, s) },
		func(s Series) { updated = append(updated, s) },
		func(s Series) { finished = append(finished, s) },
	)

	base := time.Unix(1700000000, 0)
	for i := range 8 {
		d.Add(Print{
			Symbol:    "IPUSDT",
			Side:      "buy",
			Notional:  10000,
			Qty:       1,
			Price:     2,
			Timestamp: base.Add(time.Duration(i) * 3 * time.Second),
		})
	}

	if len(detected) != 1 || len(updated) != 3 {
		t.Fatalf("expected 1 detected and 3 updates, got %d and %d", len(detected), len(updated))
	}

	last := base.Add(7 * 3 * time.Second)
	d.Sweep(last.Add(13 * time.Second))
	if len(finished) != 0 {
		t.Fatalf("series finished too early")
	}

	d.Sweep(last.Add(14 * time.Second))
	if len(finished) != 1 {
		t.Fatalf("expected series to finish, got %d", len(finished))
	}
	if finished[0].Active {
		t.Fatalf("finished series must not be active")
	}
	if finished[0].PrintsCount != 8 {
		t.Fatalf("expected 8 prints, got %d", finished[0].PrintsCount)
	}
}

func TestDropsPrintsBelowFloor(t *testing.T) {
	var detected []Series
	d := NewSeriesDetector(testConfig(), func(s Series) { detected = append(detected, s) }, nil, nil)

	base := time.Unix(1700000000, 0)
	for i := range 5 {
		d.Add(Print{
			Symbol:    "IPUSDT",
			Side:      "buy",
			Notional:  400,
			Qty:       1,
			Price:     2,
			Timestamp: base.Add(time.Duration(i) * 3 * time.Second),
		})
	}

	if len(detected) != 0 {
		t.Fatalf("expected prints below floor to be dropped, got %d", len(detected))
	}
}

func TestRandomFlowRarelyDetects(t *testing.T) {
	var detected []Series
	d := NewSeriesDetector(testConfig(), func(s Series) { detected = append(detected, s) }, nil, nil)

	rng := rand.New(rand.NewSource(1))
	ts := time.Unix(1700000000, 0)
	for range 20000 {
		ts = ts.Add(time.Duration(rng.ExpFloat64() * 3 * float64(time.Second)))
		d.Add(Print{
			Symbol:    "IPUSDT",
			Side:      "buy",
			Notional:  1000 * math.Exp(rng.NormFloat64()),
			Qty:       1,
			Price:     2,
			Timestamp: ts,
		})
	}

	if len(detected) > 2 {
		t.Fatalf("random flow produced %d detections", len(detected))
	}
	t.Logf("random flow detections: %d over 20000 prints", len(detected))
}

func TestDriftingBotBreaksSeries(t *testing.T) {
	var detected, finished []Series
	d := NewSeriesDetector(testConfig(),
		func(s Series) { detected = append(detected, s) },
		nil,
		func(s Series) { finished = append(finished, s) },
	)

	base := time.Unix(1700000000, 0)
	notional := 1500.0
	for i := range 30 {
		d.Add(Print{
			Symbol:    "ZECUSDT",
			Side:      "sell",
			Notional:  notional,
			Qty:       1,
			Price:     1500,
			Timestamp: base.Add(time.Duration(i) * time.Second),
		})
		notional *= 0.985
	}

	t.Logf("drifting bot: %d detected series, %d finished", len(detected), len(finished))
	if len(detected) > 0 {
		t.Logf("first series prints: %d", detected[0].PrintsCount)
	}
}

func TestDriftingBotWithShortWindow(t *testing.T) {
	cfg := testConfig()
	cfg.StatsWindow = 5

	var detected []Series
	d := NewSeriesDetector(cfg, func(s Series) { detected = append(detected, s) }, nil, nil)

	base := time.Unix(1700000000, 0)
	notional := 1500.0
	for i := range 30 {
		d.Add(Print{
			Symbol:    "ZECUSDT",
			Side:      "sell",
			Notional:  notional,
			Qty:       1,
			Price:     1500,
			Timestamp: base.Add(time.Duration(i) * time.Second),
		})
		notional *= 0.985
	}

	t.Logf("short window: %d detected series", len(detected))
	for i, s := range detected {
		t.Logf("series %d: prints=%d interval=%.2f", i, s.PrintsCount, s.IntervalSec)
	}
}

func TestSeriesIDsAreUniquePerCandidate(t *testing.T) {
	var detected []Series
	d := NewSeriesDetector(testConfig(), func(s Series) { detected = append(detected, s) }, nil, nil)

	base := time.Unix(1700000000, 0)
	for i := range 5 {
		ts := base.Add(time.Duration(i) * time.Second)
		d.Add(Print{Symbol: "AAAUSDT", Side: "buy", Notional: 1000, Qty: 1, Price: 2, Timestamp: ts})
		d.Add(Print{Symbol: "AAAUSDT", Side: "buy", Notional: 5000, Qty: 5, Price: 2, Timestamp: ts})
	}

	if len(detected) != 2 {
		t.Fatalf("expected 2 series, got %d", len(detected))
	}
	if detected[0].ID == detected[1].ID {
		t.Fatalf("series ids collide: %s", detected[0].ID)
	}
}

func TestRandomFlowWithShortWindow(t *testing.T) {
	cfg := testConfig()
	cfg.StatsWindow = 5

	var detected []Series
	d := NewSeriesDetector(cfg, func(s Series) { detected = append(detected, s) }, nil, nil)

	rng := rand.New(rand.NewSource(1))
	ts := time.Unix(1700000000, 0)
	for range 20000 {
		ts = ts.Add(time.Duration(rng.ExpFloat64() * 3 * float64(time.Second)))
		d.Add(Print{
			Symbol:    "IPUSDT",
			Side:      "buy",
			Notional:  1000 * math.Exp(rng.NormFloat64()),
			Qty:       1,
			Price:     2,
			Timestamp: ts,
		})
	}

	t.Logf("random flow with window 5: %d detections over 20000 prints", len(detected))
}

func TestAllowsSkippedTicks(t *testing.T) {
	var detected, finished []Series
	d := NewSeriesDetector(testConfig(),
		func(s Series) { detected = append(detected, s) },
		nil,
		func(s Series) { finished = append(finished, s) },
	)

	base := time.Unix(1700000000, 0)
	offsets := []float64{0, 1, 2, 3, 4, 6, 7, 10}
	for _, offset := range offsets {
		d.Add(Print{
			Symbol:    "BONKUSDT",
			Side:      "sell",
			Notional:  2002,
			Qty:       1,
			Price:     2,
			Timestamp: base.Add(time.Duration(offset * float64(time.Second))),
		})
	}

	if len(detected) != 1 {
		t.Fatalf("expected one series across skipped ticks, got %d", len(detected))
	}
	d.Sweep(base.Add(time.Duration(40 * float64(time.Second))))
	if len(finished) != 1 {
		t.Fatalf("expected one finished series, got %d", len(finished))
	}
	if finished[0].PrintsCount != len(offsets) {
		t.Fatalf("expected %d prints in one series, got %d", len(offsets), finished[0].PrintsCount)
	}
	if math.Abs(finished[0].IntervalSec-1) > 0.01 {
		t.Fatalf("expected base tick 1s, got %f", finished[0].IntervalSec)
	}
}

func TestRejectsTooManySkippedTicks(t *testing.T) {
	var detected []Series
	d := NewSeriesDetector(testConfig(), func(s Series) { detected = append(detected, s) }, nil, nil)

	base := time.Unix(1700000000, 0)
	offsets := []float64{0, 1, 2, 3, 4, 12, 13}
	for _, offset := range offsets {
		d.Add(Print{
			Symbol:    "BONKUSDT",
			Side:      "sell",
			Notional:  2002,
			Qty:       1,
			Price:     2,
			Timestamp: base.Add(time.Duration(offset * float64(time.Second))),
		})
	}

	if len(detected) != 1 {
		t.Fatalf("expected one series, got %d", len(detected))
	}
	if detected[0].PrintsCount != 5 {
		t.Fatalf("expected series to stop at 5 prints before the long gap, got %d", detected[0].PrintsCount)
	}
}

func TestRandomFlowBySkipLimit(t *testing.T) {
	for _, skips := range []int{1, 2, 3, 4} {
		cfg := testConfig()
		cfg.MaxSkippedTicks = skips

		var detected []Series
		d := NewSeriesDetector(cfg, func(s Series) { detected = append(detected, s) }, nil, nil)

		rng := rand.New(rand.NewSource(1))
		ts := time.Unix(1700000000, 0)
		for range 20000 {
			ts = ts.Add(time.Duration(rng.ExpFloat64() * 3 * float64(time.Second)))
			d.Add(Print{
				Symbol:    "IPUSDT",
				Side:      "buy",
				Notional:  1000 * math.Exp(rng.NormFloat64()),
				Qty:       1,
				Price:     2,
				Timestamp: ts,
			})
		}

		total := 0
		for _, s := range detected {
			total += s.PrintsCount
		}
		t.Logf("skips=%d: %d detections, %d prints captured", skips, len(detected), total)
	}
}
