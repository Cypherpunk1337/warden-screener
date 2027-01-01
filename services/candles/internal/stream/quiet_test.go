package stream

import (
	"testing"
	"time"
)

const quietMinute = int64(60000)

func newTestQuietTracker() *quietTracker {
	return newQuietTracker([]string{"1m"}, func(string) int64 { return quietMinute }, 5*time.Second)
}

func traded(minute int64, price, volume float64) liveKline {
	return liveKline{OpenTime: minute * quietMinute, CloseTime: (minute+1)*quietMinute - 1, Open: price, High: price, Low: price, Close: price, Volume: volume, QuoteVolume: volume * price}
}

func minutes(out []closedKline) []int64 {
	var got []int64
	for _, c := range out {
		got = append(got, c.kline.OpenTime/quietMinute)
	}
	return got
}

func expectMinutes(t *testing.T, out []closedKline, want ...int64) {
	t.Helper()
	got := minutes(out)
	if len(got) != len(want) {
		t.Fatalf("got minutes %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got minutes %v, want %v", got, want)
		}
	}
}

func TestQuietTrackerFillsMinutesWithoutTrades(t *testing.T) {
	q := newTestQuietTracker()
	expectMinutes(t, q.update("A", "1m", traded(10, 2, 1), false))
	out := q.update("A", "1m", traded(13, 3, 1), false)
	expectMinutes(t, out, 10, 11, 12)
	if out[0].kline.Volume != 1 {
		t.Fatalf("traded candle lost its volume: %+v", out[0])
	}
	for _, c := range out[1:] {
		if c.kline.Close != 2 || c.kline.Open != 2 || c.kline.QuoteVolume != 0 || c.kline.CloseTime != c.kline.OpenTime+quietMinute-1 {
			t.Fatalf("quiet minute is not flat: %+v", c)
		}
	}
}

func TestQuietTrackerSweepClosesPendingWithItsVolume(t *testing.T) {
	q := newTestQuietTracker()
	q.update("A", "1m", traded(10, 2, 7), false)
	expectMinutes(t, q.sweep(11*quietMinute+4000))
	out := q.sweep(11*quietMinute + 5000)
	expectMinutes(t, out, 10)
	if out[0].kline.Volume != 7 {
		t.Fatalf("pending trades replaced by a flat candle: %+v", out[0])
	}
	expectMinutes(t, q.sweep(11*quietMinute+6000))
	expectMinutes(t, q.sweep(12*quietMinute+5000), 11)
	expectMinutes(t, q.update("A", "1m", traded(12, 3, 1), false))
	expectMinutes(t, q.update("A", "1m", traded(12, 3, 1), true), 12)
	expectMinutes(t, q.sweep(13*quietMinute+5000))
}

func TestQuietTrackerReemitsLateTrades(t *testing.T) {
	q := newTestQuietTracker()
	q.update("A", "1m", traded(10, 2, 1), false)
	expectMinutes(t, q.sweep(11*quietMinute+5000), 10)
	q.update("A", "1m", traded(10, 2, 9), false)
	out := q.update("A", "1m", traded(11, 2, 1), false)
	expectMinutes(t, out, 10)
	if out[0].kline.Volume != 9 {
		t.Fatalf("late trades lost: %+v", out[0])
	}
}

func TestQuietTrackerDoesNotInventUnseenSymbols(t *testing.T) {
	q := newTestQuietTracker()
	expectMinutes(t, q.sweep(11*quietMinute+5000))
	expectMinutes(t, q.update("A", "1m", traded(20, 2, 1), false))
}
