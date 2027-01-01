package futures

import (
	"bufio"
	"encoding/json"
	"os"
	"testing"
	"time"

	"warden/exchange-clients/hyperliquid"
)

func TestHyperliquidParsesTradeStream(t *testing.T) {
	file, err := os.Open("testdata/trades.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	sides := map[string]int{}
	count := 0
	for scanner.Scan() {
		data := scanner.Bytes()
		if hyperliquid.ChannelOf(data) != "trades" {
			t.Fatalf("unexpected channel in %s", scanner.Text())
		}
		var rows []tradeRow
		if err := hyperliquid.DecodeData(data, &rows); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		for _, row := range rows {
			trade, ok := row.toTrade()
			if !ok {
				t.Fatalf("parse failed for %+v", row)
			}
			if trade.Symbol == "" || trade.Price <= 0 || trade.Qty <= 0 {
				t.Fatalf("invalid trade %+v", trade)
			}
			if trade.Side != SideBuy && trade.Side != SideSell {
				t.Fatalf("unexpected side %q", trade.Side)
			}
			if trade.Timestamp.Before(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)) {
				t.Fatalf("timestamp not in milliseconds: %s", trade.Timestamp)
			}
			sides[trade.Side]++
			count++
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Fatal("no trades in fixture")
	}
	if sides[SideBuy] == 0 || sides[SideSell] == 0 {
		t.Fatalf("one-sided fixture: %v", sides)
	}
}

func TestHyperliquidParsesMarketTickers(t *testing.T) {
	raw, err := os.ReadFile("testdata/meta_ctxs.json")
	if err != nil {
		t.Fatal(err)
	}
	tickers, err := ParseMarketTickers(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(tickers) == 0 {
		t.Fatal("no tickers parsed")
	}
	bySymbol := map[string]MarketTicker{}
	for _, ticker := range tickers {
		if ticker.Symbol == "" || ticker.LastPrice <= 0 || ticker.QuoteVolume < 0 {
			t.Fatalf("invalid ticker %+v", ticker)
		}
		bySymbol[ticker.Symbol] = ticker
	}
	btc, ok := bySymbol["BTC"]
	if !ok {
		t.Fatal("BTC missing from tickers")
	}
	if btc.QuoteVolume < 1_000_000 {
		t.Fatalf("BTC quote volume looks like base units: %f", btc.QuoteVolume)
	}
	for _, ticker := range tickers {
		if ticker.Change24h > 10 || ticker.Change24h < -10 {
			t.Fatalf("%s change must be a fraction, got %f", ticker.Symbol, ticker.Change24h)
		}
	}
}

func TestHyperliquidParsesFundingRates(t *testing.T) {
	raw, err := os.ReadFile("testdata/meta_ctxs.json")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 18, 12, 34, 56, 0, time.UTC)
	rates, err := ParseFundingRates(raw, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(rates) == 0 {
		t.Fatal("no funding rates parsed")
	}
	want := time.Date(2026, 9, 18, 13, 0, 0, 0, time.UTC).UnixMilli()
	for _, rate := range rates {
		if rate.Symbol == "" {
			t.Fatalf("empty symbol in %+v", rate)
		}
		if rate.NextFundingTime != want {
			t.Fatalf("next funding %d, want %d", rate.NextFundingTime, want)
		}
	}
}

func TestHyperliquidParsesSymbols(t *testing.T) {
	raw, err := os.ReadFile("testdata/meta_ctxs.json")
	if err != nil {
		t.Fatal(err)
	}
	var parts []json.RawMessage
	if err := json.Unmarshal(raw, &parts); err != nil {
		t.Fatal(err)
	}
	info, err := ParseSymbols(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	trading, delisted := 0, 0
	for _, s := range info.Symbols {
		if s.Symbol != s.Base {
			t.Fatalf("base must equal symbol: %+v", s)
		}
		switch s.Status {
		case StatusTrading:
			trading++
		case StatusDelisted:
			delisted++
		default:
			t.Fatalf("unexpected status %q", s.Status)
		}
	}
	if trading == 0 || delisted == 0 {
		t.Fatalf("fixture must contain both statuses: trading=%d delisted=%d", trading, delisted)
	}
}
