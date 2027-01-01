package detector

import (
	"testing"
	"time"
)

func TestTrendLinesSlopeSigns(t *testing.T) {
	var candles []Candle
	price := 100.0
	idx := 0
	add := func(p float64) {
		candles = append(candles, Candle{OpenTime: time.Unix(int64(idx*60), 0), High: p + 0.3, Low: p - 0.3, Close: p})
		idx++
	}
	for leg := 0; leg < 8; leg++ {
		for k := 0; k < 6; k++ {
			price += 1
			add(price)
		}
		for k := 0; k < 4; k++ {
			price -= 1
			add(price)
		}
	}

	lines := ComputeTrendLines(candles, 1.0, 1, 3, 0.5, 5)
	for _, l := range lines {
		if l.Side == SideResistance && l.Slope > 0 {
			t.Errorf("resistance must not ascend, got slope %v", l.Slope)
		}
		if l.Side == SideSupport && l.Slope < 0 {
			t.Errorf("support must not descend, got slope %v", l.Slope)
		}
	}
}

func TestZigzagProducesAlternatingPivots(t *testing.T) {
	var candles []Candle
	price := 100.0
	idx := 0
	add := func(p float64) {
		candles = append(candles, Candle{OpenTime: time.Unix(int64(idx*60), 0), High: p + 0.3, Low: p - 0.3, Close: p})
		idx++
	}
	for leg := 0; leg < 6; leg++ {
		for k := 0; k < 8; k++ {
			price += 1
			add(price)
		}
		for k := 0; k < 8; k++ {
			price -= 1
			add(price)
		}
	}

	pivots := zigzag(candles, 2.0)
	if len(pivots) < 2 {
		t.Fatalf("want alternating pivots, got %d", len(pivots))
	}
	for i := 1; i < len(pivots); i++ {
		if pivots[i].Side == pivots[i-1].Side {
			t.Errorf("pivots must alternate side at %d: %s then %s", i, pivots[i-1].Side, pivots[i].Side)
		}
	}
}
