package notifier

import (
	"testing"

	"warden/services/densities/internal/database"
)

func v2Base() database.V2DensitySettings {
	return database.V2DensitySettings{
		DistanceLimitPercent: 10,
		SelectedExchanges:    []string{"binance:spot"},
	}
}

func TestResolveV2(t *testing.T) {
	hidden := v2Base()
	hidden.HiddenAssets = []string{"BTC"}
	noLimit := v2Base()
	noLimit.DistanceLimitPercent = 0
	minSize := v2Base()
	minSize.MinSize = 100_000

	cases := []struct {
		name     string
		ev       event
		settings database.V2DensitySettings
		key      string
		wantTier string
		wantMult float64
		wantOk   bool
	}{
		{"small", event{BaseAsset: "BTC", SizeClass: "small", Ratio: 120, DistancePercent: -1}, v2Base(), "binance:spot", "base_tier", 120, true},
		{"medium", event{BaseAsset: "BTC", SizeClass: "medium", Ratio: 250, DistancePercent: -1}, v2Base(), "binance:spot", "tier_1", 250, true},
		{"large", event{BaseAsset: "BTC", SizeClass: "large", Ratio: 600, DistancePercent: 2}, v2Base(), "binance:spot", "tier_2", 600, true},
		{"legacy_only_wall", event{BaseAsset: "BTC", BaseSize: 100_000, VolumeUSDT: 200_000, DistancePercent: 1}, v2Base(), "binance:spot", "", 0, false},
		{"exchange_not_selected", event{BaseAsset: "BTC", SizeClass: "large", DistancePercent: 1}, v2Base(), "bybit:linear", "", 0, false},
		{"too_far", event{BaseAsset: "BTC", SizeClass: "large", DistancePercent: -11}, v2Base(), "binance:spot", "", 0, false},
		{"default_limit_applies", event{BaseAsset: "BTC", SizeClass: "large", DistancePercent: 11}, noLimit, "binance:spot", "", 0, false},
		{"hidden_asset", event{BaseAsset: "BTC", SizeClass: "large", DistancePercent: 1}, hidden, "binance:spot", "", 0, false},
		{"below_min_size", event{BaseAsset: "BTC", SizeClass: "large", VolumeUSDT: 40_000, Ratio: 600, DistancePercent: 1}, minSize, "binance:spot", "", 0, false},
		{"at_min_size", event{BaseAsset: "BTC", SizeClass: "large", VolumeUSDT: 100_000, Ratio: 600, DistancePercent: 1}, minSize, "binance:spot", "tier_2", 600, true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tier, mult, ok := resolveV2(c.ev, c.key, c.settings)
			if ok != c.wantOk {
				t.Fatalf("ok = %v, want %v (tier %q)", ok, c.wantOk, tier)
			}
			if ok && (tier != c.wantTier || mult != c.wantMult) {
				t.Fatalf("got %q %v, want %q %v", tier, mult, c.wantTier, c.wantMult)
			}
		})
	}
}

func legacyBase() database.LegacyDensitySettings {
	return database.LegacyDensitySettings{
		DistanceLimitPercent: 10,
		SelectedExchanges:    []string{"binance:spot", "binance:futures"},
		MinSizes:             map[string]float64{"binance:spot": 200_000},
		Tier1Multiplier:      5,
		Tier2Multiplier:      10,
	}
}

func ptr(v float64) *float64 { return &v }

func TestResolveLegacy(t *testing.T) {
	withOverride := legacyBase()
	withOverride.Overrides = []database.DensitySymbolOverride{{
		BaseAsset: "ETH", Visible: true, MinSizeSpot: 50_000, MinSizeFutures: 1_000_000,
		Exchanges: []string{"binance:spot", "binance:futures"}, Tier1Multiplier: ptr(2), Tier2Multiplier: ptr(3),
	}}
	hiddenOverride := legacyBase()
	hiddenOverride.Overrides = []database.DensitySymbolOverride{{BaseAsset: "ETH", Visible: false, Exchanges: []string{"binance:spot"}}}
	narrowOverride := legacyBase()
	narrowOverride.Overrides = []database.DensitySymbolOverride{{BaseAsset: "ETH", Visible: true, MinSizeFutures: 100_000, Exchanges: []string{"binance:futures"}}}

	wall := func(asset string, volume, base float64) event {
		return event{BaseAsset: asset, VolumeUSDT: volume, BaseSize: base, DistancePercent: 1}
	}

	cases := []struct {
		name     string
		ev       event
		settings database.LegacyDensitySettings
		key      string
		wantTier string
		wantMult float64
		wantOk   bool
	}{
		{"exchange_min_size_is_base", wall("BTC", 1_000_000, 100_000), legacyBase(), "binance:spot", "tier_1", 5, true},
		{"below_exchange_min_size", wall("BTC", 150_000, 100_000), legacyBase(), "binance:spot", "", 0, false},
		{"default_min_size", wall("BTC", 1_000_000, 100_000), legacyBase(), "binance:futures", "tier_2", 10, true},
		{"symbol_base_above_min_size", wall("BTC", 20_000_000, 5_000_000), legacyBase(), "binance:futures", "base_tier", 4, true},
		{"below_symbol_base", wall("BTC", 4_000_000, 5_000_000), legacyBase(), "binance:futures", "", 0, false},
		{"legacy_disabled", wall("BTC", 4_000_000, 0), legacyBase(), "binance:futures", "", 0, false},
		{"override_spot_min_and_multipliers", wall("ETH", 250_000, 100_000), withOverride, "binance:spot", "tier_1", 2.5, true},
		{"override_tier2", wall("ETH", 300_000, 100_000), withOverride, "binance:spot", "tier_2", 3, true},
		{"override_futures_min", wall("ETH", 900_000, 100_000), withOverride, "binance:futures", "", 0, false},
		{"override_hidden", wall("ETH", 5_000_000, 100_000), hiddenOverride, "binance:spot", "", 0, false},
		{"override_exchanges", wall("ETH", 5_000_000, 100_000), narrowOverride, "binance:spot", "", 0, false},
		{"exchange_not_selected", wall("BTC", 5_000_000, 100_000), legacyBase(), "bybit:linear", "", 0, false},
		{"too_far", event{BaseAsset: "BTC", VolumeUSDT: 5_000_000, BaseSize: 100_000, DistancePercent: -12}, legacyBase(), "binance:futures", "", 0, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tier, mult, ok := resolveLegacy(c.ev, c.key, c.settings)
			if ok != c.wantOk {
				t.Fatalf("ok = %v, want %v (tier %q)", ok, c.wantOk, tier)
			}
			if ok && (tier != c.wantTier || mult != c.wantMult) {
				t.Fatalf("got %q %v, want %q %v", tier, mult, c.wantTier, c.wantMult)
			}
		})
	}
}

func TestTierGates(t *testing.T) {
	v2 := database.V2DensitySettings{SmallTgEnabled: false, MediumTgEnabled: true, LargeTgEnabled: true}
	if v2TierEnabled("base_tier", v2) || !v2TierEnabled("tier_1", v2) || !v2TierEnabled("tier_2", v2) {
		t.Fatalf("v2TierEnabled mismatch")
	}
	legacy := database.LegacyDensitySettings{BaseTierTgEnabled: true, Tier1TgEnabled: false, Tier2TgEnabled: true}
	if !legacyTierEnabled("base_tier", legacy) || legacyTierEnabled("tier_1", legacy) || !legacyTierEnabled("tier_2", legacy) {
		t.Fatalf("legacyTierEnabled mismatch")
	}
}
