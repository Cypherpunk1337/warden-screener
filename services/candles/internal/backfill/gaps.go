package backfill

import "warden/services/candles/internal/database"

type Gap struct {
	After  int64
	Before int64
}

func DetectGaps(openTimes []int64, intervalMs int64) []Gap {
	if len(openTimes) < 2 {
		return nil
	}
	var gaps []Gap
	for i := 0; i < len(openTimes)-1; i++ {
		if openTimes[i+1]-openTimes[i] > intervalMs {
			gaps = append(gaps, Gap{
				After:  openTimes[i],
				Before: openTimes[i+1],
			})
		}
	}
	return gaps
}

func gapsFromRanges(ranges []database.GapRange) []Gap {
	gaps := make([]Gap, len(ranges))
	for i, r := range ranges {
		gaps[i] = Gap{After: r.After, Before: r.Before}
	}
	return gaps
}
