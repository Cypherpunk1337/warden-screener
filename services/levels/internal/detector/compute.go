package detector

import (
	"math"
	"time"
)

type Level struct {
	Side         Side
	Price        float64
	FirstPivot   time.Time
	TouchCount   int
	Touches      []time.Time
	Breakout     bool
	BreakoutTime *time.Time
}

func ComputeLevels(candles []Candle, lookback, exclude int, tolerancePct float64) []Level {
	pivots := detectPivots(candles, lookback, exclude)
	levels := clusterPivots(pivots, tolerancePct)
	markBreakouts(candles, levels, tolerancePct)
	return levels
}

func detectPivots(candles []Candle, lookback, exclude int) []PivotPoint {
	var pivots []PivotPoint
	for i := lookback; i < len(candles)-exclude; i++ {
		c := candles[i]
		isHigh := true
		isLow := true
		for j := i - lookback; j < i; j++ {
			if candles[j].High >= c.High {
				isHigh = false
			}
			if candles[j].Low <= c.Low {
				isLow = false
			}
		}
		for j := i + 1; j <= i+exclude; j++ {
			if candles[j].High >= c.High {
				isHigh = false
			}
			if candles[j].Low <= c.Low {
				isLow = false
			}
		}
		if isHigh {
			pivots = append(pivots, PivotPoint{Side: SideResistance, Price: c.High, CandleIndex: i, CandleOpenTime: c.OpenTime})
		}
		if isLow {
			pivots = append(pivots, PivotPoint{Side: SideSupport, Price: c.Low, CandleIndex: i, CandleOpenTime: c.OpenTime})
		}
	}
	return pivots
}

func clusterPivots(pivots []PivotPoint, tolerancePct float64) []Level {
	var levels []Level
	for _, p := range pivots {
		best := -1
		bestDist := 0.0
		for idx := range levels {
			if levels[idx].Side != p.Side {
				continue
			}
			dist := math.Abs(p.Price-levels[idx].Price) / levels[idx].Price * 100.0
			if dist <= tolerancePct && (best == -1 || dist < bestDist) {
				best = idx
				bestDist = dist
			}
		}
		if best == -1 {
			levels = append(levels, Level{
				Side:       p.Side,
				Price:      p.Price,
				FirstPivot: p.CandleOpenTime,
				TouchCount: 1,
				Touches:    []time.Time{p.CandleOpenTime},
			})
			continue
		}
		levels[best].TouchCount++
		levels[best].Touches = append(levels[best].Touches, p.CandleOpenTime)
	}
	return levels
}

func markBreakouts(candles []Candle, levels []Level, tolerancePct float64) {
	for i := range levels {
		lvl := &levels[i]
		threshold := lvl.Price * tolerancePct / 100.0
		for _, c := range candles {
			if !c.OpenTime.After(lvl.FirstPivot) {
				continue
			}
			if lvl.Side == SideResistance && c.High > lvl.Price+threshold {
				t := c.OpenTime
				lvl.Breakout = true
				lvl.BreakoutTime = &t
				break
			}
			if lvl.Side == SideSupport && c.Low < lvl.Price-threshold {
				t := c.OpenTime
				lvl.Breakout = true
				lvl.BreakoutTime = &t
				break
			}
		}
	}
}
