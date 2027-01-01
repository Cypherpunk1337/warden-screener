package density

import (
	"strings"
	"testing"
)

func TestFormatClusterMessages(t *testing.T) {
	ntf := notification{
		Kind: "appeared", Exchange: "aster", MarketType: "spot", Symbol: "ASTERUSDT", Side: "ask",
		VolumeUSDT: 735000, DistancePercent: 9.2, Tier: "tier_2", Multiplier: 1219,
		Cluster: true, PriceFrom: 0.791, PriceTo: 0.794, LevelsCount: 5,
	}
	msg := formatAppearedHTML(ntf)
	for _, want := range []string{"Новый крупный завал", "0.791–0.794", "5 ур.", "ASTERUSDT"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message %q must contain %q", msg, want)
		}
	}
	ntf.Kind = "approach"
	if msg := formatSignalHTML(ntf); !strings.Contains(msg, "Подход к крупному завалу") {
		t.Fatalf("unexpected approach message %q", msg)
	}
	ntf.Cluster = false
	ntf.Tier = "base_tier"
	if msg := formatAppearedHTML(ntf); !strings.Contains(msg, "Малая плотность") {
		t.Fatalf("plain density wording changed: %q", msg)
	}
}

func TestFormatWordingByMode(t *testing.T) {
	cases := []struct {
		mode, tier, kind, want string
	}{
		{"legacy", "base_tier", "appeared", "Новая Базовая плотность"},
		{"legacy", "tier_1", "appeared", "Новая Средняя плотность"},
		{"legacy", "tier_2", "appeared", "Новая Большая плотность"},
		{"legacy", "tier_2", "approach", "Подход к Большой плотности"},
		{"legacy", "base_tier", "erosion", "Разъедание Базовой плотности"},
		{"v2", "base_tier", "appeared", "Новая Малая плотность"},
		{"v2", "tier_2", "appeared", "Новая Крупная плотность"},
		{"v2", "tier_2", "approach", "Подход к Крупной плотности"},
		{"", "tier_1", "appeared", "Новая Средняя плотность"},
	}
	for _, c := range cases {
		ntf := notification{Mode: c.mode, Kind: c.kind, Tier: c.tier, Symbol: "BTCUSDT", Side: "bid", VolumeUSDT: 1_000_000}
		msg := formatSignalHTML(ntf)
		if c.kind == "appeared" {
			msg = formatAppearedHTML(ntf)
		}
		if !strings.Contains(msg, c.want) {
			t.Fatalf("%s/%s/%s: %q must contain %q", c.mode, c.tier, c.kind, msg, c.want)
		}
	}
}
