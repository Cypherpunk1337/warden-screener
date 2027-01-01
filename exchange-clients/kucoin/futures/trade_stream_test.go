package futures

import (
	"bufio"
	"os"
	"testing"
	"time"
)

func TestKucoinFuturesParseRecordedTrades(t *testing.T) {
	file, err := os.Open("testdata/trade.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	count := 0
	for scanner.Scan() {
		trade, ok := parseTrade(scanner.Bytes())
		if !ok {
			t.Fatalf("parse failed: %s", scanner.Text())
		}
		if trade.Symbol != "XBTUSDTM" || trade.Price <= 0 || trade.Qty <= 0 || (trade.Side != "buy" && trade.Side != "sell") {
			t.Fatalf("unexpected trade %+v from %s", trade, scanner.Text())
		}
		if trade.Timestamp.Before(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
			t.Fatalf("timestamp must be nanoseconds: %v", trade.Timestamp)
		}
		count++
	}
	if count < 10 {
		t.Fatalf("recorded traffic too small: %d", count)
	}
	trade, ok := parseTrade([]byte(`{"T":"trade.FUTURES", "P":1, "d":{"E":1,"M":1789660244177000000,"S":"sell","p":"76593.7","q":"0.5","s":"ETHUSDTM","ti":"1"}}`))
	if !ok || trade.Symbol != "ETHUSDTM" || trade.Side != "sell" || trade.Price != 76593.7 || trade.Qty != 0.5 || trade.Timestamp.UnixNano() != 1789660244177000000 {
		t.Fatalf("unexpected trade %+v", trade)
	}
	if _, ok := parseTrade([]byte(`{"T":"obu.FUTURES", "d":{"s":"BTC-USDT","p":"1","q":"1","S":"buy","M":1789660244177000000}}`)); ok {
		t.Fatal("non trade message accepted")
	}
}
