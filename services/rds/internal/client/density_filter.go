package client

import (
	"slices"
	"strings"

	"warden/services/rds/internal/message"
)

type densityOverride struct {
	visible   bool
	minSpot   float64
	minFuture float64
	exchanges map[string]struct{}
	tier1     float64
	tier2     float64
}

type densityFilter struct {
	mode       uint8
	exchanges  map[string]struct{}
	minSizes   map[string]float64
	defaultMin float64
	tier1      float64
	tier2      float64
	visible    [3]bool
	overrides  map[string]densityOverride
	classes    map[string]struct{}
	hidden     map[string]struct{}
}

func toSet(items []string, upper bool) map[string]struct{} {
	set := make(map[string]struct{}, len(items))
	for _, item := range items {
		if upper {
			item = strings.ToUpper(item)
		}
		set[item] = struct{}{}
	}
	return set
}

func newDensityFilter(mode uint8, f *message.DensityFilter) *densityFilter {
	if f == nil || mode == 0 {
		return nil
	}
	df := &densityFilter{
		mode:       mode,
		exchanges:  toSet(f.Exchanges, false),
		minSizes:   f.MinSizes,
		defaultMin: f.DefaultMinSize,
		tier1:      f.Tier1Multiplier,
		tier2:      f.Tier2Multiplier,
		visible:    [3]bool{f.BaseTierVisible, f.Tier1Visible, f.Tier2Visible},
		overrides:  make(map[string]densityOverride, len(f.Overrides)),
		classes:    toSet(f.Classes, false),
		hidden:     toSet(f.HiddenAssets, true),
	}
	for _, o := range f.Overrides {
		df.overrides[strings.ToUpper(o.BaseAsset)] = densityOverride{
			visible:   o.Visible,
			minSpot:   o.MinSizeSpot,
			minFuture: o.MinSizeFutures,
			exchanges: toSet(o.Exchanges, false),
			tier1:     o.Tier1Multiplier,
			tier2:     o.Tier2Multiplier,
		}
	}
	return df
}

func (f *densityFilter) passes(s *message.DensityState) bool {
	if s == nil {
		return false
	}
	key := s.Exchange + ":" + s.MarketType
	asset := strings.ToUpper(s.BaseAsset)
	if f.mode == message.DensityV2 {
		if s.SizeClass == "" || s.VolumeUSDT < f.defaultMin {
			return false
		}
		if _, ok := f.classes[s.SizeClass]; !ok {
			return false
		}
		if _, ok := f.exchanges[key]; !ok {
			return false
		}
		_, hidden := f.hidden[asset]
		return !hidden
	}
	if s.Kind == "cluster" || s.BaseSize <= 0 || s.VolumeUSDT < s.BaseSize {
		return false
	}
	minSize := f.defaultMin
	tier1, tier2 := f.tier1, f.tier2
	if o, ok := f.overrides[asset]; ok {
		if !o.visible {
			return false
		}
		if _, ok := o.exchanges[key]; !ok {
			return false
		}
		minSize = o.minFuture
		if s.MarketType == "spot" {
			minSize = o.minSpot
		}
		if o.tier1 > 0 {
			tier1 = o.tier1
		}
		if o.tier2 > 0 {
			tier2 = o.tier2
		}
	} else {
		if _, ok := f.exchanges[key]; !ok {
			return false
		}
		if v, ok := f.minSizes[key]; ok {
			minSize = v
		}
	}
	if s.VolumeUSDT < minSize {
		return false
	}
	multiplier := s.VolumeUSDT / max(s.BaseSize, minSize)
	return f.visible[legacyTier(multiplier, tier1, tier2)]
}

func legacyTier(multiplier, tier1, tier2 float64) int {
	tiers := []struct {
		index int
		mult  float64
	}{{1, tier1}, {2, tier2}}
	slices.SortStableFunc(tiers, func(a, b struct {
		index int
		mult  float64
	}) int {
		switch {
		case a.mult > b.mult:
			return -1
		case a.mult < b.mult:
			return 1
		}
		return 0
	})
	for _, t := range tiers {
		if multiplier >= t.mult {
			return t.index
		}
	}
	return 0
}
