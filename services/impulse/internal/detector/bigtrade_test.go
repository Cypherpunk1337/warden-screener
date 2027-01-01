package detector

import (
	"testing"
	"time"
)

func collectBigTrades(window time.Duration) (*BigTradeDetector, *[]BigTrade) {
	var out []BigTrade
	d := NewBigTradeDetector(window, nil, func(bt BigTrade) { out = append(out, bt) })
	return d, &out
}

func atMs(ms int64) time.Time {
	return time.UnixMilli(1_700_000_000_000 + ms)
}

func TestBigTradeGluesChainByGapBetweenNeighbours(t *testing.T) {
	d, out := collectBigTrades(time.Millisecond)
	for i, ms := range []int64{0, 1, 2, 3} {
		d.Add("X", 100+float64(i), 1, true, atMs(ms), int64(i+1), int64(i+1))
	}
	d.Flush(atMs(10))
	if len(*out) != 1 || (*out)[0].Trades != 4 || (*out)[0].Levels != 4 {
		t.Fatalf("want one trade of 4 parts, got %+v", *out)
	}
	if !(*out)[0].Timestamp.Equal(atMs(0)) {
		t.Fatalf("timestamp must be the first part, got %v", (*out)[0].Timestamp)
	}
}

func TestBigTradeSplitsOnGapAboveWindow(t *testing.T) {
	d, out := collectBigTrades(time.Millisecond)
	d.Add("X", 100, 1, true, atMs(0), 1, 1)
	d.Add("X", 101, 1, true, atMs(1), 2, 2)
	d.Add("X", 102, 1, true, atMs(3), 3, 3)
	d.Flush(atMs(10))
	if len(*out) != 2 || (*out)[0].Trades != 2 || (*out)[1].Trades != 1 {
		t.Fatalf("want 2+1, got %+v", *out)
	}
}

func TestBigTradeSplitsOnSideChange(t *testing.T) {
	d, out := collectBigTrades(time.Millisecond)
	d.Add("X", 100, 1, true, atMs(0), 1, 1)
	d.Add("X", 100, 1, false, atMs(0), 2, 2)
	d.Flush(atMs(10))
	if len(*out) != 2 || (*out)[0].Side != "buy" || (*out)[1].Side != "sell" {
		t.Fatalf("want buy then sell, got %+v", *out)
	}
}

func TestBigTradeFlushWaitsForGapSinceLastPart(t *testing.T) {
	d, out := collectBigTrades(time.Millisecond)
	d.Add("X", 100, 1, true, atMs(0), 1, 1)
	d.Add("X", 101, 1, true, atMs(1), 2, 2)
	d.Add("X", 102, 1, true, atMs(2), 3, 3)
	d.Flush(atMs(3))
	if len(*out) != 0 {
		t.Fatalf("group must stay open within window of last part, got %+v", *out)
	}
	d.Flush(atMs(4))
	if len(*out) != 1 || (*out)[0].Trades != 3 {
		t.Fatalf("want one closed trade of 3 parts, got %+v", *out)
	}
}
