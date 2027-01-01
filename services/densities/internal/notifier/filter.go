package notifier

import (
	"math"
	"slices"
	"sort"
	"strings"

	"warden/services/densities/internal/database"
)

type event struct {
	Exchange    string  `json:"exchange"`
	MarketType  string  `json:"market_type"`
	Symbol      string  `json:"symbol"`
	BaseAsset   string  `json:"base_asset"`
	Side        string  `json:"side"`
	Price       float64 `json:"price"`
	VolumeUSDT  float64 `json:"volume_usdt"`
	BaseSize    float64 `json:"base_size"`
	SizeClass   string  `json:"size_class"`
	Ratio       float64 `json:"ratio"`
	Crossed1xAt float64 `json:"crossed_1x_at"`
	Kind        string  `json:"kind"`
	ClusterID   string  `json:"cluster_id"`
	PriceFrom   float64 `json:"price_from"`
	PriceTo     float64 `json:"price_to"`
	Levels      []struct {
		Price float64 `json:"price"`
	} `json:"levels"`
	DistancePercent float64 `json:"distance_percent"`
}

func inLegacy(ev event) bool {
	return ev.Kind != "cluster" && ev.BaseSize > 0 && ev.VolumeUSDT >= ev.BaseSize
}

func inV2(ev event) bool {
	return ev.SizeClass != ""
}

func inMode(ev event, mode string) bool {
	if mode == database.DensityModeV2 {
		return inV2(ev)
	}
	return inLegacy(ev)
}

func withinDistance(ev event, limit float64) bool {
	if limit <= 0 {
		limit = DefaultDistanceLimitPercent
	}
	return math.Abs(ev.DistancePercent) <= limit
}

func resolve(ev event, exchangeKey string, u userSettings) (string, float64, bool) {
	if u.Mode == database.DensityModeV2 {
		tier, mult, ok := resolveV2(ev, exchangeKey, *u.V2)
		return tier, mult, ok && v2TierEnabled(tier, *u.V2)
	}
	tier, mult, ok := resolveLegacy(ev, exchangeKey, *u.Legacy)
	return tier, mult, ok && legacyTierEnabled(tier, *u.Legacy)
}

func tierForClass(sizeClass string) string {
	switch sizeClass {
	case "medium":
		return "tier_1"
	case "large":
		return "tier_2"
	default:
		return "base_tier"
	}
}

func resolveV2(ev event, exchangeKey string, s database.V2DensitySettings) (string, float64, bool) {
	if !inV2(ev) || !withinDistance(ev, s.DistanceLimitPercent) || ev.VolumeUSDT < s.MinSize {
		return "", 0, false
	}
	if !slices.Contains(s.SelectedExchanges, exchangeKey) {
		return "", 0, false
	}
	if slices.Contains(s.HiddenAssets, ev.BaseAsset) {
		return "", 0, false
	}
	return tierForClass(ev.SizeClass), ev.Ratio, true
}

func v2TierEnabled(tier string, s database.V2DensitySettings) bool {
	switch tier {
	case "tier_1":
		return s.MediumTgEnabled
	case "tier_2":
		return s.LargeTgEnabled
	default:
		return s.SmallTgEnabled
	}
}

func isSpotKey(exchangeKey string) bool {
	return strings.HasSuffix(exchangeKey, ":spot")
}

func resolveLegacy(ev event, exchangeKey string, s database.LegacyDensitySettings) (string, float64, bool) {
	if !inLegacy(ev) || !withinDistance(ev, s.DistanceLimitPercent) {
		return "", 0, false
	}

	override := findOverride(s.Overrides, ev.BaseAsset)
	if override != nil {
		if !override.Visible || !slices.Contains(override.Exchanges, exchangeKey) {
			return "", 0, false
		}
	} else if !slices.Contains(s.SelectedExchanges, exchangeKey) {
		return "", 0, false
	}

	var minSize float64
	if override != nil {
		if isSpotKey(exchangeKey) {
			minSize = override.MinSizeSpot
		} else {
			minSize = override.MinSizeFutures
		}
	} else {
		v, ok := s.MinSizes[exchangeKey]
		if !ok {
			v = DefaultNotificationMinSize
		}
		minSize = v
	}
	if minSize <= 0 || ev.VolumeUSDT < minSize {
		return "", 0, false
	}

	baseSize := max(ev.BaseSize, minSize)
	mult := ev.VolumeUSDT / baseSize

	tier1Mult := s.Tier1Multiplier
	tier2Mult := s.Tier2Multiplier
	if override != nil {
		if override.Tier1Multiplier != nil && *override.Tier1Multiplier > 0 {
			tier1Mult = *override.Tier1Multiplier
		}
		if override.Tier2Multiplier != nil && *override.Tier2Multiplier > 0 {
			tier2Mult = *override.Tier2Multiplier
		}
	}

	type tierOpt struct {
		key        string
		multiplier float64
	}
	tiers := []tierOpt{
		{"tier_1", tier1Mult},
		{"tier_2", tier2Mult},
	}
	sort.Slice(tiers, func(i, j int) bool { return tiers[i].multiplier > tiers[j].multiplier })

	for _, t := range tiers {
		if mult >= t.multiplier {
			return t.key, mult, true
		}
	}
	return "base_tier", mult, true
}

func legacyTierEnabled(tier string, s database.LegacyDensitySettings) bool {
	switch tier {
	case "tier_1":
		return s.Tier1TgEnabled
	case "tier_2":
		return s.Tier2TgEnabled
	default:
		return s.BaseTierTgEnabled
	}
}

func findOverride(overrides []database.DensitySymbolOverride, baseAsset string) *database.DensitySymbolOverride {
	for i := range overrides {
		if overrides[i].BaseAsset == baseAsset {
			return &overrides[i]
		}
	}
	return nil
}
