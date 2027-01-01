package relay

import (
	"testing"

	"warden/services/rds/internal/message"
)

func TestDensityRouteKeepsPreviousState(t *testing.T) {
	tr := newDensityModes()
	key := "binance:futures:BTCUSDT:bid:100"
	first := message.DensityState{SizeClass: "small", BaseSize: 100_000, VolumeUSDT: 50_000}
	r := tr.route(key, "appeared", first)
	if r.Prev != nil || r.Now != first {
		t.Fatalf("first event has no previous state, got %+v", r)
	}
	second := message.DensityState{BaseSize: 100_000, VolumeUSDT: 150_000}
	r = tr.route(key, "updated", second)
	if r.Prev == nil || *r.Prev != first || r.Now != second {
		t.Fatalf("update must carry the previous state, got %+v", r)
	}
	r = tr.route(key, "disappeared", second)
	if r.Prev == nil || *r.Prev != second {
		t.Fatalf("disappeared must carry the previous state, got %+v", r)
	}
	if _, ok := tr.last[key]; ok {
		t.Fatal("disappeared must drop the key")
	}
}

func TestDensityStateModes(t *testing.T) {
	legacy := message.DensityState{BaseSize: 100_000, VolumeUSDT: 150_000}
	v2 := message.DensityState{SizeClass: "small", BaseSize: 100_000, VolumeUSDT: 50_000}
	cluster := message.DensityState{Kind: "cluster", SizeClass: "large", BaseSize: 100_000, VolumeUSDT: 900_000}
	if legacy.Modes() != message.DensityLegacy || v2.Modes() != message.DensityV2 || cluster.Modes() != message.DensityV2 {
		t.Fatalf("modes: legacy=%b v2=%b cluster=%b", legacy.Modes(), v2.Modes(), cluster.Modes())
	}
}
