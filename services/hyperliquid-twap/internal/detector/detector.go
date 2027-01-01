package detector

import (
	"math"
	"strconv"

	"warden/services/hyperliquid-twap/internal/hl"
)

const FirstFillWindowMs int64 = 60_000

var Milestones = []int{25, 50, 75, 100}

type Match struct {
	TwapID      int64
	ExecutedSz  float64
	ExecutedNtl float64
}

func MatchAndProgress(hypurrStartMs int64, matchCoin, side string, fills []hl.SliceFill) (Match, bool) {
	if matchCoin == "" {
		return Match{}, false
	}

	groups := make(map[int64][]hl.Fill)
	for _, sf := range fills {
		if sf.TwapID == 0 {
			continue
		}
		if sf.Fill.Coin != matchCoin || sf.Fill.Side != side {
			continue
		}
		groups[sf.TwapID] = append(groups[sf.TwapID], sf.Fill)
	}

	bestTID := int64(0)
	bestDelta := FirstFillWindowMs + 1
	for tid, fs := range groups {
		firstTime := int64(math.MaxInt64)
		for _, f := range fs {
			if f.Time < firstTime {
				firstTime = f.Time
			}
		}
		delta := firstTime - hypurrStartMs
		if delta < 0 {
			delta = -delta
		}
		if delta > FirstFillWindowMs {
			continue
		}
		if delta < bestDelta {
			bestDelta = delta
			bestTID = tid
		}
	}

	if bestTID == 0 {
		return Match{}, false
	}

	sz, ntl := sumFills(groups[bestTID])
	return Match{TwapID: bestTID, ExecutedSz: sz, ExecutedNtl: ntl}, true
}

func ProgressForTwap(twapID int64, matchCoin, side string, fills []hl.SliceFill) (float64, float64) {
	matched := make([]hl.Fill, 0, len(fills))
	for _, sf := range fills {
		if sf.TwapID != twapID {
			continue
		}
		if sf.Fill.Coin != matchCoin || sf.Fill.Side != side {
			continue
		}
		matched = append(matched, sf.Fill)
	}
	return sumFills(matched)
}

func MilestonesCrossed(executedSz, totalSz float64, published map[int]bool) []int {
	if totalSz <= 0 {
		return nil
	}
	pct := executedSz / totalSz * 100.0
	var crossed []int
	for _, m := range Milestones {
		if pct >= float64(m) && !published[m] {
			crossed = append(crossed, m)
		}
	}
	return crossed
}

func sumFills(fills []hl.Fill) (float64, float64) {
	sz := 0.0
	ntl := 0.0
	for _, f := range fills {
		s, err := strconv.ParseFloat(f.Sz, 64)
		if err != nil {
			continue
		}
		p, err := strconv.ParseFloat(f.Px, 64)
		if err != nil {
			continue
		}
		sz += s
		ntl += s * p
	}
	return sz, ntl
}
