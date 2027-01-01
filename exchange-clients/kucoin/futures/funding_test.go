package futures

import (
	"os"
	"testing"
	"time"
)

func TestKucoinFundingParsesRecordedMessage(t *testing.T) {
	raw, err := os.ReadFile("testdata/funding.txt")
	if err != nil {
		t.Fatal(err)
	}
	updates := ParseFundingRates(raw)
	if len(updates) < 100 {
		t.Fatalf("expected all contracts, got %d", len(updates))
	}
	seen := map[string]bool{}
	for _, u := range updates {
		if u.Symbol == "" || seen[u.Symbol] {
			t.Fatalf("bad symbol %q", u.Symbol)
		}
		seen[u.Symbol] = true
		next := time.UnixMilli(u.NextFundingTime)
		if next.Before(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) || next.After(time.Now().Add(48*time.Hour)) {
			t.Fatalf("next funding time out of range for %s: %v", u.Symbol, next)
		}
		if u.Rate < -1 || u.Rate > 1 {
			t.Fatalf("funding rate out of range for %s: %v", u.Symbol, u.Rate)
		}
	}
	if len(ParseFundingRates([]byte(`{"T":"kline.FUTURES","d":{"s":"XBTUSDTM"}}`))) != 0 {
		t.Fatal("non funding message accepted")
	}
	if len(ParseFundingRates([]byte(`{"T":"funding-fee-all-symbols","d":[{"s":"XBTUSDTM","fr":"0.0001","nt":0}]}`))) != 0 {
		t.Fatal("entry without next funding time accepted")
	}
}
