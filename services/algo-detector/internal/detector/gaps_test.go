package detector

import (
	"math"
	"math/rand"
	"testing"
	"time"
)

func testGapConfig() GapConfig {
	return GapConfig{
		VolumeTolerance:     0.05,
		MinPrints:           10,
		MinUnitSec:          0.5,
		MaxUnitSec:          10,
		MaxGapTicks:         8,
		MaxGapSec:           30,
		MaxResidual:         0.15,
		MinSkipShare:        0.3,
		MinStepShare:        0.25,
		MinPrintNotional:    500,
		StatsWindow:         20,
		MaxPrintsStored:     200,
		MaxCandidatesPerKey: 8,
	}
}

func walPrint(ts time.Time, notional float64) Print {
	return Print{Symbol: "WALUSDT", Side: "buy", Notional: notional, Qty: 10000, Price: notional / 10000, Timestamp: ts}
}

var walGaps = []float64{
	3.97, 7.06, 0.96, 1.00, 3.05, 0.95, 1.01, 1.02, 0.99, 3.05, 1.98, 3.01, 0.95, 2.05, 3.99, 2.05,
	0.92, 1.00, 1.04, 1.00, 0.98, 4.05, 1.08, 23.02, 0.97, 3.04, 5.02, 2.95, 3.08, 4.02, 6.14, 4.82,
	0.99, 6.10, 0.97, 6.10, 4.93, 0.96, 1.01, 0.99, 2.03, 0.96, 1.00, 2.02, 2.13, 18.03, 6.04, 6.95,
	4.03, 0.97, 2.04, 4.06, 2.95, 3.99,
}

func TestGapDetectsBotWithSkippedTicks(t *testing.T) {
	var detected, finished []Series
	d := NewGapDetector(testGapConfig(),
		func(s Series) { detected = append(detected, s) },
		nil,
		func(s Series) { finished = append(finished, s) },
	)

	ts := time.Unix(1700000000, 0)
	d.Add(walPrint(ts, 537))
	for i, gap := range walGaps {
		ts = ts.Add(time.Duration(gap * float64(time.Second)))
		d.Add(walPrint(ts, 537+float64(i%3)))
		d.Sweep(ts)
	}
	d.Sweep(ts.Add(time.Minute))

	if len(detected) != 1 {
		t.Fatalf("expected one detected series, got %d", len(detected))
	}
	if len(finished) != 1 {
		t.Fatalf("expected one finished series, got %d", len(finished))
	}
	if finished[0].PrintsCount < len(walGaps)-1 {
		t.Fatalf("expected at least %d prints, got %d", len(walGaps)-1, finished[0].PrintsCount)
	}
	if math.Abs(finished[0].IntervalSec-1) > 0.05 {
		t.Fatalf("expected unit near 1s, got %.3f", finished[0].IntervalSec)
	}
}

func TestGapFindsUnitWithoutSingleTickStart(t *testing.T) {
	var detected []Series
	d := NewGapDetector(testGapConfig(), func(s Series) { detected = append(detected, s) }, nil, nil)

	ts := time.Unix(1700000000, 0)
	d.Add(walPrint(ts, 537))
	for _, ticks := range []int{3, 5, 3, 3, 4, 1, 6, 1, 1, 2, 1, 2, 1} {
		ts = ts.Add(time.Duration(ticks) * 2 * time.Second)
		d.Add(walPrint(ts, 537))
	}

	if len(detected) != 1 {
		t.Fatalf("expected one detected series, got %d", len(detected))
	}
	if math.Abs(detected[0].IntervalSec-2) > 0.01 {
		t.Fatalf("expected unit 2s, got %.3f", detected[0].IntervalSec)
	}
}

func TestGapIgnoresEvenSeries(t *testing.T) {
	var detected []Series
	d := NewGapDetector(testGapConfig(), func(s Series) { detected = append(detected, s) }, nil, nil)

	ts := time.Unix(1700000000, 0)
	for range 40 {
		d.Add(walPrint(ts, 1000))
		ts = ts.Add(2 * time.Second)
	}

	if len(detected) != 0 {
		t.Fatalf("even series belongs to pattern p, got %d gap detections", len(detected))
	}
}

func TestGapForeignPrintDoesNotBreakSeries(t *testing.T) {
	var finished []Series
	d := NewGapDetector(testGapConfig(), nil, nil, func(s Series) { finished = append(finished, s) })

	ts := time.Unix(1700000000, 0)
	d.Add(walPrint(ts, 537))
	for i, gap := range walGaps[:30] {
		ts = ts.Add(time.Duration(gap * float64(time.Second)))
		d.Add(walPrint(ts, 537))
		if i == 15 {
			d.Add(walPrint(ts.Add(430*time.Millisecond), 538))
		}
	}
	d.Sweep(ts.Add(time.Minute))

	if len(finished) != 1 {
		t.Fatalf("expected one finished series, got %d", len(finished))
	}
	if finished[0].PrintsCount != 31 {
		t.Fatalf("expected 31 prints, got %d", finished[0].PrintsCount)
	}
}

func TestGapFinishesAfterLongPause(t *testing.T) {
	var detected, finished []Series
	d := NewGapDetector(testGapConfig(),
		func(s Series) { detected = append(detected, s) },
		nil,
		func(s Series) { finished = append(finished, s) },
	)

	ts := time.Unix(1700000000, 0)
	d.Add(walPrint(ts, 537))
	for _, gap := range walGaps[:20] {
		ts = ts.Add(time.Duration(gap * float64(time.Second)))
		d.Add(walPrint(ts, 537))
	}
	d.Sweep(ts.Add(29 * time.Second))
	if len(finished) != 0 {
		t.Fatalf("series finished before max gap")
	}
	d.Sweep(ts.Add(31 * time.Second))
	if len(detected) != 1 || len(finished) != 1 {
		t.Fatalf("expected one detected and finished series, got %d/%d", len(detected), len(finished))
	}
	if finished[0].Active {
		t.Fatalf("finished series must be inactive")
	}
}

func TestGapIgnoresUnevenVolumes(t *testing.T) {
	var detected []Series
	d := NewGapDetector(testGapConfig(), func(s Series) { detected = append(detected, s) }, nil, nil)

	ts := time.Unix(1700000000, 0)
	d.Add(walPrint(ts, 1000))
	for i, gap := range walGaps {
		ts = ts.Add(time.Duration(gap * float64(time.Second)))
		notional := 1000.0
		if i%2 == 0 {
			notional = 1150
		}
		d.Add(walPrint(ts, notional))
	}

	if len(detected) != 0 {
		t.Fatalf("expected no detections, got %d", len(detected))
	}
}

func TestGapRandomFlowRarelyDetects(t *testing.T) {
	var detected []Series
	d := NewGapDetector(testGapConfig(), func(s Series) { detected = append(detected, s) }, nil, nil)

	rng := rand.New(rand.NewSource(1))
	ts := time.Unix(1700000000, 0)
	for range 20000 {
		ts = ts.Add(time.Duration(rng.ExpFloat64() * 3 * float64(time.Second)))
		d.Add(Print{Symbol: "IPUSDT", Side: "buy", Notional: 1000 * math.Exp(rng.NormFloat64()), Qty: 1, Price: 2, Timestamp: ts})
		d.Sweep(ts)
	}

	if len(detected) > 2 {
		t.Fatalf("random flow produced %d detections", len(detected))
	}
	t.Logf("random flow detections: %d over 20000 prints", len(detected))
}

func TestGapRoundSizeRandomTimingRarelyDetects(t *testing.T) {
	var detected []Series
	d := NewGapDetector(testGapConfig(), func(s Series) { detected = append(detected, s) }, nil, nil)

	rng := rand.New(rand.NewSource(2))
	ts := time.Unix(1700000000, 0)
	const prints = 5000
	for range prints {
		ts = ts.Add(time.Duration((0.5 + rng.ExpFloat64()*4) * float64(time.Second)))
		d.Add(Print{Symbol: "IPUSDT", Side: "buy", Notional: 1000, Qty: 500, Price: 2, Timestamp: ts})
		d.Sweep(ts)
	}

	if len(detected) > 5 {
		t.Fatalf("round-size random flow produced %d detections over %d prints", len(detected), prints)
	}
	t.Logf("round-size random flow detections: %d over %d prints", len(detected), prints)
}
