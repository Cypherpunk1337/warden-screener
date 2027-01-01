package main

import (
	"testing"
	"time"

	"warden/services/metrics/internal/database"
)

func TestCandleMetricsBufferMergesNullsAndRestores(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	b := newCandleMetricsBuffer(nil, "ex", "mk")
	now := time.Now()

	b.set(database.CandleMetric{Symbol: "A", NATR: f(1), Correlation: f(0.3), UpdatedAt: now})
	b.set(database.CandleMetric{Symbol: "A", NATR: f(2), Range5m: f(7), UpdatedAt: now.Add(time.Second)})

	rows := b.take()
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	row := rows[0]
	if *row.NATR != 2 || *row.Correlation != 0.3 || *row.Range5m != 7 || !row.UpdatedAt.Equal(now.Add(time.Second)) {
		t.Fatalf("unexpected merged row: %+v", row)
	}
	if again := b.take(); again != nil {
		t.Fatalf("buffer not cleared: %+v", again)
	}

	b.set(database.CandleMetric{Symbol: "A", NATR: f(3), UpdatedAt: now.Add(2 * time.Second)})
	b.restore(rows)
	restored := b.take()
	if len(restored) != 1 || *restored[0].NATR != 3 || *restored[0].Range5m != 7 || *restored[0].Correlation != 0.3 {
		t.Fatalf("restore overwrote newer values: %+v", restored)
	}
}

func TestTickerMetricEqual(t *testing.T) {
	one, two := int64(1), int64(2)
	oneAgain := int64(1)
	base := database.TickerMetric{Symbol: "A", Volume24hUSDT: 10, Change24hPct: 1.5, TradeCount24h: &one}
	cases := []struct {
		name string
		b    database.TickerMetric
		want bool
	}{
		{"same values, different pointers", database.TickerMetric{Symbol: "A", Volume24hUSDT: 10, Change24hPct: 1.5, TradeCount24h: &oneAgain}, true},
		{"volume changed", database.TickerMetric{Symbol: "A", Volume24hUSDT: 11, Change24hPct: 1.5, TradeCount24h: &one}, false},
		{"change changed", database.TickerMetric{Symbol: "A", Volume24hUSDT: 10, Change24hPct: 1.6, TradeCount24h: &one}, false},
		{"count changed", database.TickerMetric{Symbol: "A", Volume24hUSDT: 10, Change24hPct: 1.5, TradeCount24h: &two}, false},
		{"count became nil", database.TickerMetric{Symbol: "A", Volume24hUSDT: 10, Change24hPct: 1.5}, false},
	}
	for _, tc := range cases {
		if got := tickerMetricEqual(base, tc.b); got != tc.want {
			t.Fatalf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	if !tickerMetricEqual(database.TickerMetric{}, database.TickerMetric{}) {
		t.Fatal("nil counts must be equal")
	}
}
