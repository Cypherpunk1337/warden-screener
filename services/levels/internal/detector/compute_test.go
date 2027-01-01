package detector

import (
	"testing"
	"time"
)

func c(i int, high, low, close float64) Candle {
	return Candle{OpenTime: time.Unix(int64(i*60), 0), High: high, Low: low, Close: close}
}

func TestComputeLevelsClustersPivots(t *testing.T) {
	lows := []float64{5, 4, 3.0, 4, 5, 4, 3.001, 4, 5}
	var candles []Candle
	for i, low := range lows {
		candles = append(candles, c(i, 100, low, 50))
	}

	levels := ComputeLevels(candles, 2, 1, 0.2)

	if len(levels) != 1 {
		t.Fatalf("want 1 level, got %d: %+v", len(levels), levels)
	}
	l := levels[0]
	if l.Side != SideSupport {
		t.Errorf("want support, got %s", l.Side)
	}
	if l.Price != 3.0 {
		t.Errorf("want price 3.0 (first pivot), got %v", l.Price)
	}
	if l.TouchCount != 2 {
		t.Errorf("want touch count 2, got %d", l.TouchCount)
	}
	if !l.FirstPivot.Equal(time.Unix(120, 0)) {
		t.Errorf("want first pivot at idx2, got %v", l.FirstPivot)
	}
	if l.Breakout {
		t.Errorf("want no breakout")
	}
}

func TestComputeLevelsBreakout(t *testing.T) {
	lows := []float64{5, 4, 3.0, 4, 5, 4, 3.001, 4, 5}
	closes := []float64{50, 50, 50, 50, 50, 50, 50, 50, 50}
	var candles []Candle
	for i := range lows {
		candles = append(candles, c(i, 100, lows[i], closes[i]))
	}
	candles = append(candles, c(9, 100, 2.9, 3.5))

	levels := ComputeLevels(candles, 2, 1, 0.2)

	if len(levels) != 1 {
		t.Fatalf("want 1 level, got %d", len(levels))
	}
	l := levels[0]
	if !l.Breakout {
		t.Fatalf("want breakout")
	}
	if l.BreakoutTime == nil || !l.BreakoutTime.Equal(time.Unix(540, 0)) {
		t.Errorf("want breakout at idx9, got %v", l.BreakoutTime)
	}
}
