package detector

import (
	"fmt"
	"math"
	"sort"
	"time"
)

type TrendPoint struct {
	Index int
	Time  time.Time
	Price float64
}

type TrendLine struct {
	Side        Side
	Slope       float64
	Start       TrendPoint
	End         TrendPoint
	TouchCount  int
	Touches     []time.Time
	TouchPrices []float64
}

func ComputeTrendLines(candles []Candle, minMovePct float64, minBars, minPoints int, tolerancePct float64, maxPerSide int) []TrendLine {
	pivots := zigzag(candles, minMovePct)

	var support, resistance []PivotPoint
	for _, p := range pivots {
		if p.Side == SideSupport {
			support = append(support, p)
		} else {
			resistance = append(resistance, p)
		}
	}

	var lines []TrendLine
	lines = append(lines, trendLinesForSide(candles, support, SideSupport, minBars, minPoints, tolerancePct)...)
	lines = append(lines, trendLinesForSide(candles, resistance, SideResistance, minBars, minPoints, tolerancePct)...)
	return selectBestLines(lines, maxPerSide)
}

func trendLinesForSide(candles []Candle, pivots []PivotPoint, side Side, minBars, minPoints int, tolerancePct float64) []TrendLine {
	n := len(pivots)
	if n < minPoints {
		return nil
	}

	seen := make(map[string]bool)
	var lines []TrendLine

	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			a, b := pivots[i], pivots[j]
			if b.CandleIndex-a.CandleIndex < minBars {
				continue
			}
			slope := (b.Price - a.Price) / float64(b.CandleIndex-a.CandleIndex)
			if (side == SideResistance && slope > 0) || (side == SideSupport && slope < 0) {
				continue
			}

			members := []int{i, j}
			lastIdx := b.CandleIndex
			for k := j + 1; k < n; k++ {
				lp := a.Price + slope*float64(pivots[k].CandleIndex-a.CandleIndex)
				if lp <= 0 {
					continue
				}
				if math.Abs(pivots[k].Price-lp)/lp*100.0 <= tolerancePct && pivots[k].CandleIndex-lastIdx >= minBars {
					members = append(members, k)
					lastIdx = pivots[k].CandleIndex
				}
			}
			if len(members) < minPoints {
				continue
			}

			key := setKey(members)
			if seen[key] {
				continue
			}
			seen[key] = true

			if trendLinePierced(candles, side, a.CandleIndex, a.Price, slope, tolerancePct, a.CandleIndex) {
				continue
			}

			touches := make([]time.Time, len(members))
			touchPrices := make([]float64, len(members))
			for idx, m := range members {
				touches[idx] = pivots[m].CandleOpenTime
				touchPrices[idx] = pivots[m].Price
			}

			lines = append(lines, TrendLine{
				Side:  side,
				Slope: slope,
				Start: TrendPoint{
					Index: a.CandleIndex,
					Time:  candles[a.CandleIndex].OpenTime,
					Price: a.Price,
				},
				End: TrendPoint{
					Index: lastIdx,
					Time:  candles[lastIdx].OpenTime,
					Price: a.Price + slope*float64(lastIdx-a.CandleIndex),
				},
				TouchCount:  len(members),
				Touches:     touches,
				TouchPrices: touchPrices,
			})
		}
	}
	return lines
}

func trendLinePierced(candles []Candle, side Side, anchorIdx int, anchorPrice, slope, tolerancePct float64, fromIdx int) bool {
	for idx := fromIdx; idx < len(candles); idx++ {
		lp := anchorPrice + slope*float64(idx-anchorIdx)
		if lp <= 0 {
			continue
		}
		thr := lp * tolerancePct / 100.0
		if side == SideSupport && candles[idx].Low < lp-thr {
			return true
		}
		if side == SideResistance && candles[idx].High > lp+thr {
			return true
		}
	}
	return false
}

func setKey(members []int) string {
	return fmt.Sprint(members)
}

func selectBestLines(lines []TrendLine, maxPerSide int) []TrendLine {
	bySide := map[Side][]TrendLine{}
	for _, l := range lines {
		bySide[l.Side] = append(bySide[l.Side], l)
	}
	var out []TrendLine
	for _, group := range bySide {
		sort.Slice(group, func(i, j int) bool {
			if group[i].TouchCount != group[j].TouchCount {
				return group[i].TouchCount > group[j].TouchCount
			}
			return (group[i].End.Index - group[i].Start.Index) > (group[j].End.Index - group[j].Start.Index)
		})
		var kept []TrendLine
		for _, cand := range group {
			overlap := false
			for _, k := range kept {
				if sharedTouches(cand, k) >= 2 {
					overlap = true
					break
				}
			}
			if overlap {
				continue
			}
			kept = append(kept, cand)
			if len(kept) >= maxPerSide {
				break
			}
		}
		out = append(out, kept...)
	}
	return out
}

func sharedTouches(a, b TrendLine) int {
	set := make(map[int64]bool, len(a.Touches))
	for _, t := range a.Touches {
		set[t.UnixMilli()] = true
	}
	cnt := 0
	for _, t := range b.Touches {
		if set[t.UnixMilli()] {
			cnt++
		}
	}
	return cnt
}

func zigzag(candles []Candle, minMovePct float64) []PivotPoint {
	n := len(candles)
	if n < 2 {
		return nil
	}
	thr := minMovePct / 100.0

	var pivots []PivotPoint
	upLeg := true
	hiIdx, hiPrice := 0, candles[0].High
	loIdx, loPrice := 0, candles[0].Low

	for i := 1; i < n; i++ {
		c := candles[i]
		if upLeg {
			if c.High >= hiPrice {
				hiPrice, hiIdx = c.High, i
			} else if (hiPrice-c.Low)/hiPrice >= thr {
				pivots = append(pivots, PivotPoint{Side: SideResistance, Price: hiPrice, CandleIndex: hiIdx, CandleOpenTime: candles[hiIdx].OpenTime})
				upLeg = false
				loPrice, loIdx = c.Low, i
			}
		} else {
			if c.Low <= loPrice {
				loPrice, loIdx = c.Low, i
			} else if (c.High-loPrice)/loPrice >= thr {
				pivots = append(pivots, PivotPoint{Side: SideSupport, Price: loPrice, CandleIndex: loIdx, CandleOpenTime: candles[loIdx].OpenTime})
				upLeg = true
				hiPrice, hiIdx = c.High, i
			}
		}
	}
	return pivots
}
