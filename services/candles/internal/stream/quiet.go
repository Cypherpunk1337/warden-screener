package stream

import "time"

type liveKline struct {
	OpenTime    int64
	CloseTime   int64
	Open        float64
	High        float64
	Low         float64
	Close       float64
	Volume      float64
	QuoteVolume float64
}

type liveKlineKey struct {
	symbol   string
	interval string
}

type trackedKline struct {
	kline  liveKline
	closed bool
}

type closedKline struct {
	symbol   string
	interval string
	kline    liveKline
}

type quietTracker struct {
	delayMs     int64
	intervalsMs map[string]int64
	swept       map[string]int64
	last        map[liveKlineKey]trackedKline
}

func newQuietTracker(intervals []string, intervalMs func(string) int64, delay time.Duration) *quietTracker {
	t := &quietTracker{
		delayMs:     delay.Milliseconds(),
		intervalsMs: make(map[string]int64, len(intervals)),
		swept:       make(map[string]int64, len(intervals)),
		last:        make(map[liveKlineKey]trackedKline),
	}
	for _, interval := range intervals {
		if ms := intervalMs(interval); ms > 0 {
			t.intervalsMs[interval] = ms
		}
	}
	return t
}

func (t *quietTracker) update(symbol, interval string, k liveKline, closed bool) []closedKline {
	key := liveKlineKey{symbol: symbol, interval: interval}
	prev, exists := t.last[key]
	if exists && k.OpenTime < prev.kline.OpenTime {
		return nil
	}
	if exists && k.OpenTime == prev.kline.OpenTime && prev.closed && k == prev.kline {
		return nil
	}
	var out []closedKline
	if exists && k.OpenTime > prev.kline.OpenTime {
		out = t.finish(out, key, prev, k.OpenTime)
	}
	if closed {
		out = append(out, closedKline{symbol: symbol, interval: interval, kline: k})
	}
	t.last[key] = trackedKline{kline: k, closed: closed}
	return out
}

func (t *quietTracker) sweep(now int64) []closedKline {
	var out []closedKline
	for interval, ms := range t.intervalsMs {
		end := (now - t.delayMs) / ms * ms
		if end <= t.swept[interval] {
			continue
		}
		t.swept[interval] = end
		for key, prev := range t.last {
			if key.interval != interval || prev.kline.OpenTime >= end {
				continue
			}
			out = t.finish(out, key, prev, end)
			if last := end - ms; last > prev.kline.OpenTime {
				t.last[key] = trackedKline{kline: flatKline(prev.kline.Close, last, ms), closed: true}
			} else {
				t.last[key] = trackedKline{kline: prev.kline, closed: true}
			}
		}
	}
	return out
}

func (t *quietTracker) finish(out []closedKline, key liveKlineKey, prev trackedKline, end int64) []closedKline {
	if !prev.closed {
		out = append(out, closedKline{symbol: key.symbol, interval: key.interval, kline: prev.kline})
	}
	ms := t.intervalsMs[key.interval]
	if ms <= 0 {
		return out
	}
	for open := prev.kline.OpenTime + ms; open < end; open += ms {
		out = append(out, closedKline{symbol: key.symbol, interval: key.interval, kline: flatKline(prev.kline.Close, open, ms)})
	}
	return out
}

func flatKline(price float64, openTime, ms int64) liveKline {
	return liveKline{OpenTime: openTime, CloseTime: openTime + ms - 1, Open: price, High: price, Low: price, Close: price}
}
