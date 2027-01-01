package config

import "testing"

func TestParseSymbolsMins(t *testing.T) {
	got := ParseSymbolsMins("BTC:5000000, eth:3000000,bad,XRP:x,1000PEPE:300000,ZERO:0")
	want := map[string]float64{"BTC": 5_000_000, "ETH": 3_000_000, "1000PEPE": 300_000}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s = %v, want %v", k, got[k], v)
		}
	}
}
