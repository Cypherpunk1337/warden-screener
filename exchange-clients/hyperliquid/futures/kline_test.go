package futures

import (
	"bufio"
	"math"
	"os"
	"testing"
	"time"

	"warden/exchange-clients/hyperliquid"
)

func TestHyperliquidKlineParsesRecordedStream(t *testing.T) {
	file, err := os.Open("testdata/candle.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	count := 0
	for scanner.Scan() {
		data := scanner.Bytes()
		if hyperliquid.ChannelOf(data) != "candle" {
			t.Fatalf("unexpected channel in %s", scanner.Text())
		}
		var row candleRow
		if err := hyperliquid.DecodeData(data, &row); err != nil {
			t.Fatalf("decode failed: %v (%s)", err, scanner.Text())
		}
		kline, ok := row.toKline()
		if !ok {
			t.Fatalf("parse failed: %s", scanner.Text())
		}
		if row.Symbol == "" || !SupportedInterval(row.Interval) {
			t.Fatalf("bad symbol/interval %q %q", row.Symbol, row.Interval)
		}
		if kline.OpenTime <= 0 || kline.CloseTime <= kline.OpenTime {
			t.Fatalf("invalid times %+v", kline)
		}
		if kline.Low > kline.High || kline.Open < kline.Low || kline.Open > kline.High || kline.Close < kline.Low || kline.Close > kline.High {
			t.Fatalf("inconsistent ohlc %+v", kline)
		}
		if kline.CloseTime-kline.OpenTime+1 != IntervalMs(row.Interval) {
			t.Fatalf("interval mismatch %+v for %s", kline, row.Interval)
		}
		count++
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Fatal("no candles in fixture")
	}
}

func TestHyperliquidKlineParsesRestSnapshot(t *testing.T) {
	raw, err := os.ReadFile("testdata/candles_rest.json")
	if err != nil {
		t.Fatal(err)
	}
	klines, err := ParseKlines(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(klines) == 0 {
		t.Fatal("no klines parsed")
	}
	for i, k := range klines {
		if k.Volume < 0 || k.QuoteVolume < 0 {
			t.Fatalf("negative volume %+v", k)
		}
		want := k.Volume * (k.High + k.Low + k.Close) / 3
		if math.Abs(k.QuoteVolume-want) > 1e-9 {
			t.Fatalf("quote volume %f, want %f", k.QuoteVolume, want)
		}
		if i > 0 && klines[i-1].OpenTime >= k.OpenTime {
			t.Fatalf("not sorted at %d: %d >= %d", i, klines[i-1].OpenTime, k.OpenTime)
		}
	}
}

func TestHyperliquidTickSize(t *testing.T) {
	cases := map[int]string{5: "0.1", 4: "0.01", 2: "0.0001", 0: "0.000001", 6: "1"}
	for szDecimals, want := range cases {
		if got := TickSize(szDecimals); got != want {
			t.Fatalf("TickSize(%d) = %q, want %q", szDecimals, got, want)
		}
	}
}

func TestHyperliquidNextFundingTimeIsHourly(t *testing.T) {
	now := time.Date(2026, 9, 18, 12, 34, 56, 0, time.UTC)
	got := time.UnixMilli(NextFundingTime(now)).UTC()
	want := time.Date(2026, 9, 18, 13, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("next funding %s, want %s", got, want)
	}
}
