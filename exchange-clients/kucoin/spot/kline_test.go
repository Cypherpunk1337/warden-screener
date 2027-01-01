package spot

import (
	"bufio"
	"os"
	"strings"
	"testing"
	"time"
)

func TestKucoinSpotKlineParsesRecordedStream(t *testing.T) {
	file, err := os.Open("testdata/kline.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	seen := map[string]bool{}
	count := 0
	for scanner.Scan() {
		msg, ok := parseKlineMessage(scanner.Bytes())
		if !ok {
			t.Fatalf("parse failed: %s", scanner.Text())
		}
		if msg.symbol == "" || msg.symbol == "false" || msg.symbol == "true" {
			t.Fatalf("symbol collided with the S flag: %q", msg.symbol)
		}
		if msg.kline.OpenTime <= 0 || msg.kline.CloseTime <= msg.kline.OpenTime || msg.kline.Open <= 0 || msg.kline.QuoteVolume < 0 {
			t.Fatalf("invalid kline %+v from %s", msg.kline, scanner.Text())
		}
		if msg.kline.CloseTime-msg.kline.OpenTime+1 != IntervalMs(map[string]string{"1min": "1m", "5min": "5m"}[msg.interval]) {
			t.Fatalf("interval mismatch for %s: %+v", msg.interval, msg.kline)
		}
		seen[msg.interval] = true
		count++
	}
	if count < 5 || !seen["1min"] {
		t.Fatalf("recorded traffic too small: %d %v", count, seen)
	}
	if _, ok := parseKlineMessage([]byte(`{"T":"trade.SPOT", "d":{"s":"BTC-USDT","p":"1","q":"1"}}`)); ok {
		t.Fatal("non kline message accepted")
	}
}

func TestKucoinSpotKlineParsesRestResponse(t *testing.T) {
	raw, err := os.ReadFile("testdata/kline_rest.json")
	if err != nil {
		t.Fatal(err)
	}
	klines, err := ParseKlines(raw, "1m")
	if err != nil {
		t.Fatal(err)
	}
	if len(klines) < 10 {
		t.Fatalf("expected a page of candles, got %d", len(klines))
	}
	for i := 1; i < len(klines); i++ {
		if klines[i].OpenTime <= klines[i-1].OpenTime {
			t.Fatalf("candles must be sorted ascending: %d %d", klines[i-1].OpenTime, klines[i].OpenTime)
		}
	}
	k := klines[0]
	if k.CloseTime != k.OpenTime+60000-1 || k.High < k.Low || k.Open <= 0 || k.QuoteVolume < 0 {
		t.Fatalf("unexpected candle %+v", k)
	}
	if k.OpenTime%60000 != 0 || time.UnixMilli(k.OpenTime).Before(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("open time must be milliseconds aligned to the interval: %d (%v)", k.OpenTime, time.UnixMilli(k.OpenTime))
	}
	if _, err := ParseKlines(raw, "7m"); err == nil {
		t.Fatal("unsupported interval accepted")
	}
	path, err := KlinesPath("BTC-USDT", "1d", 100, 200)
	if err != nil || !strings.Contains(path, "interval=1day") || !strings.Contains(path, "tradeType=SPOT") || !strings.Contains(path, "startAt=100") || !strings.Contains(path, "endAt=200") {
		t.Fatalf("unexpected path %q %v", path, err)
	}
}
