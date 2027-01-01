package client

import (
	"testing"

	"warden/services/rds/internal/message"
)

func TestSubscriptionMaxDistance(t *testing.T) {
	sub := subscription{MaxDistance: 5}
	if !subscriptionMatches(sub, "binance", "futures", "BTCUSDT", "BTC", "appeared", "", 0, 0, 3, nil) {
		t.Fatal("density within distance must pass")
	}
	if subscriptionMatches(sub, "binance", "futures", "BTCUSDT", "BTC", "updated", "", 0, 0, 7, nil) {
		t.Fatal("density beyond distance must be dropped")
	}
	if !subscriptionMatches(sub, "binance", "futures", "BTCUSDT", "BTC", "disappeared", "", 0, 0, -1, nil) {
		t.Fatal("events without distance must pass")
	}
	if !subscriptionMatches(subscription{}, "binance", "futures", "BTCUSDT", "BTC", "updated", "", 0, 0, 50, nil) {
		t.Fatal("no max distance means no filter")
	}
}

func legacyWall(volume float64) message.DensityState {
	return message.DensityState{Exchange: "binance", MarketType: "futures", BaseAsset: "BTC", BaseSize: 100_000, VolumeUSDT: volume}
}

func v2Wall(class string) message.DensityState {
	return message.DensityState{Exchange: "binance", MarketType: "futures", BaseAsset: "BTC", SizeClass: class, BaseSize: 100_000, VolumeUSDT: 50_000}
}

func route(prev *message.DensityState, now message.DensityState) *message.DensityRoute {
	return &message.DensityRoute{Prev: prev, Now: now}
}

func TestSubscriptionDensityMode(t *testing.T) {
	v2 := subscription{DensityMode: message.DensityV2}
	legacyOnly := route(nil, legacyWall(150_000))
	if subscriptionMatches(v2, "binance", "futures", "BTCUSDT", "BTC", "updated", "", 0, 0, 1, legacyOnly) {
		t.Fatal("v2 subscription must skip legacy-only walls")
	}
	if !subscriptionMatches(v2, "binance", "futures", "BTCUSDT", "BTC", "updated", "", 0, 0, 1, route(nil, v2Wall("small"))) {
		t.Fatal("v2 subscription must get walls in v2")
	}
	was := v2Wall("small")
	if !subscriptionMatches(v2, "binance", "futures", "BTCUSDT", "BTC", "updated", "", 0, 0, 1, route(&was, legacyWall(150_000))) {
		t.Fatal("leaving v2 must reach the v2 subscription once")
	}
	if !subscriptionMatches(subscription{}, "binance", "futures", "BTCUSDT", "BTC", "updated", "", 0, 0, 1, legacyOnly) {
		t.Fatal("subscription without mode gets everything")
	}
	if !subscriptionMatches(v2, "impulse", "futures", "BTCUSDT", "BTC", "", "", 0, 0, -1, nil) {
		t.Fatal("non-density messages are not mode scoped")
	}
}

func legacyFilterSub() subscription {
	return subscription{DensityMode: message.DensityLegacy, DensityFilter: newDensityFilter(message.DensityLegacy, &message.DensityFilter{
		Exchanges:       []string{"binance:futures"},
		MinSizes:        map[string]float64{"binance:futures": 400_000},
		DefaultMinSize:  100_000,
		Tier1Multiplier: 3,
		Tier2Multiplier: 5,
		BaseTierVisible: false,
		Tier1Visible:    false,
		Tier2Visible:    true,
		Overrides: []message.DensityFilterOverride{
			{BaseAsset: "PEPE", Visible: false, MinSizeSpot: 1, MinSizeFutures: 1, Exchanges: []string{"binance:futures"}},
			{BaseAsset: "SOL", Visible: true, MinSizeSpot: 100_000, MinSizeFutures: 200_000, Exchanges: []string{"bybit:linear"}, Tier2Multiplier: 2},
		},
	})}
}

func TestLegacyFilterMatchesBoardRules(t *testing.T) {
	sub := legacyFilterSub()
	cases := []struct {
		name string
		st   message.DensityState
		want bool
	}{
		{"below user min size", message.DensityState{Exchange: "binance", MarketType: "futures", BaseAsset: "ETH", BaseSize: 100_000, VolumeUSDT: 300_000}, false},
		{"tier 1 hidden", message.DensityState{Exchange: "binance", MarketType: "futures", BaseAsset: "ETH", BaseSize: 100_000, VolumeUSDT: 1_500_000}, false},
		{"tier 2 visible", message.DensityState{Exchange: "binance", MarketType: "futures", BaseAsset: "ETH", BaseSize: 100_000, VolumeUSDT: 2_000_000}, true},
		{"exchange not selected", message.DensityState{Exchange: "bybit", MarketType: "linear", BaseAsset: "ETH", BaseSize: 100_000, VolumeUSDT: 9_000_000}, false},
		{"hidden coin", message.DensityState{Exchange: "binance", MarketType: "futures", BaseAsset: "pepe", BaseSize: 100_000, VolumeUSDT: 9_000_000}, false},
		{"override exchange and multiplier", message.DensityState{Exchange: "bybit", MarketType: "linear", BaseAsset: "SOL", BaseSize: 100_000, VolumeUSDT: 400_000}, true},
		{"override excludes other exchanges", message.DensityState{Exchange: "binance", MarketType: "futures", BaseAsset: "SOL", BaseSize: 100_000, VolumeUSDT: 9_000_000}, false},
		{"not in legacy", message.DensityState{Exchange: "binance", MarketType: "futures", BaseAsset: "ETH", BaseSize: 100_000, VolumeUSDT: 90_000, SizeClass: "large"}, false},
		{"cluster", message.DensityState{Exchange: "binance", MarketType: "futures", BaseAsset: "ETH", Kind: "cluster", BaseSize: 100_000, VolumeUSDT: 9_000_000}, false},
	}
	for _, c := range cases {
		st := c.st
		if got := sub.densityPasses(&st); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestLegacyFilterLeavingViewIsDelivered(t *testing.T) {
	sub := legacyFilterSub()
	visible := message.DensityState{Exchange: "binance", MarketType: "futures", BaseAsset: "ETH", BaseSize: 100_000, VolumeUSDT: 2_000_000}
	shrunk := visible
	shrunk.VolumeUSDT = 1_200_000
	if !subscriptionMatches(sub, "binance", "futures", "ETHUSDT", "ETH", "updated", "", 0, 0, 1, route(&visible, shrunk)) {
		t.Fatal("wall leaving the user's view must be delivered once")
	}
	if subscriptionMatches(sub, "binance", "futures", "ETHUSDT", "ETH", "updated", "", 0, 0, 1, route(&shrunk, shrunk)) {
		t.Fatal("wall outside the view must not be delivered")
	}
}

func TestV2FilterClassesAndHidden(t *testing.T) {
	sub := subscription{DensityMode: message.DensityV2, DensityFilter: newDensityFilter(message.DensityV2, &message.DensityFilter{
		Exchanges: []string{"binance:futures"}, Classes: []string{"large"}, HiddenAssets: []string{"doge"},
	})}
	large := v2Wall("large")
	small := v2Wall("small")
	hidden := v2Wall("large")
	hidden.BaseAsset = "DOGE"
	if !sub.densityPasses(&large) || sub.densityPasses(&small) || sub.densityPasses(&hidden) {
		t.Fatal("v2 filter must keep only visible classes of not hidden coins")
	}
}

func TestV2FilterMinSize(t *testing.T) {
	sub := subscription{DensityMode: message.DensityV2, DensityFilter: newDensityFilter(message.DensityV2, &message.DensityFilter{
		Exchanges: []string{"binance:futures"}, Classes: []string{"large"}, DefaultMinSize: 100_000,
	})}
	small := v2Wall("large")
	small.VolumeUSDT = 40_000
	big := v2Wall("large")
	big.VolumeUSDT = 100_000
	if sub.densityPasses(&small) || !sub.densityPasses(&big) {
		t.Fatal("v2 filter must drop walls below the user's min size")
	}
	if !subscriptionMatches(sub, "binance", "futures", "BTCUSDT", "BTC", "updated", "", 0, 0, 1, route(&big, small)) {
		t.Fatal("wall shrinking below min size must be delivered once")
	}
	if subscriptionMatches(sub, "binance", "futures", "BTCUSDT", "BTC", "updated", "", 0, 0, 1, route(&small, small)) {
		t.Fatal("wall below min size must not be delivered")
	}
	sub.EventTypes = []string{"appeared", "disappeared"}
	if !subscriptionMatches(sub, "binance", "futures", "BTCUSDT", "BTC", "updated", "", 0, 0, 1, route(&small, big)) {
		t.Fatal("wall growing past min size counts as an appearance")
	}
}

func TestMatchingReportsEnteredSubscriptions(t *testing.T) {
	c := &Client{subscriptions: map[string][]subscription{
		"density": {{ID: "board", DensityMode: message.DensityLegacy}, {ID: "scalp", DensityMode: message.DensityV2}},
	}}
	prev := message.DensityState{Exchange: "binance", MarketType: "futures", BaseAsset: "BTC", BaseSize: 100_000, VolumeUSDT: 150_000}
	now := prev
	now.SizeClass = "small"
	ids, entered := c.MatchingSubscriptionIDs("density", "binance", "futures", "BTCUSDT", "BTC", "updated", "", 0, 0, 1, route(&prev, now))
	if len(ids) != 2 || len(entered) != 1 || entered[0] != "scalp" {
		t.Fatalf("ids=%v entered=%v", ids, entered)
	}
}

func TestUpdatedEnteringFilterCountsAsAppearance(t *testing.T) {
	sub := legacyFilterSub()
	sub.EventTypes = []string{"appeared", "disappeared"}
	prev := message.DensityState{Exchange: "binance", MarketType: "futures", BaseAsset: "ETH", BaseSize: 100_000, VolumeUSDT: 1_200_000}
	now := prev
	now.VolumeUSDT = 2_100_000
	if !subscriptionMatches(sub, "binance", "futures", "ETHUSDT", "ETH", "updated", "", 0, 0, 1, route(&prev, now)) {
		t.Fatal("updated that enters the user's view must pass")
	}
	if subscriptionMatches(sub, "binance", "futures", "ETHUSDT", "ETH", "updated", "", 0, 0, 1, route(&now, now)) {
		t.Fatal("plain updated must still be filtered by event types")
	}
	if subscriptionMatches(sub, "binance", "futures", "ETHUSDT", "ETH", "updated", "", 0, 0, 1, route(nil, now)) {
		t.Fatal("unknown wall update after restart is not an appearance")
	}
}
