package message

import "encoding/json"

type Inbound struct {
	Type           string         `json:"type"`
	Channel        string         `json:"channel"`
	SubscriptionID string         `json:"subscription_id,omitempty"`
	Symbol         string         `json:"symbol,omitempty"`
	BaseAsset      string         `json:"base_asset,omitempty"`
	BaseAssets     []string       `json:"base_assets,omitempty"`
	Filters        []Filter       `json:"filters,omitempty"`
	EventTypes     []string       `json:"event_types,omitempty"`
	Timeframes     []string       `json:"timeframes,omitempty"`
	MinAmount      float64        `json:"min_amount,omitempty"`
	MinMove        float64        `json:"min_move,omitempty"`
	MaxDistance    float64        `json:"max_distance,omitempty"`
	Mode           string         `json:"mode,omitempty"`
	DensityFilter  *DensityFilter `json:"density_filter,omitempty"`
}

type DensityFilterOverride struct {
	BaseAsset       string   `json:"base_asset"`
	Visible         bool     `json:"visible"`
	MinSizeSpot     float64  `json:"min_size_spot"`
	MinSizeFutures  float64  `json:"min_size_futures"`
	Exchanges       []string `json:"exchanges"`
	Tier1Multiplier float64  `json:"tier_1_multiplier,omitempty"`
	Tier2Multiplier float64  `json:"tier_2_multiplier,omitempty"`
}

type DensityFilter struct {
	Exchanges       []string                `json:"exchanges"`
	MinSizes        map[string]float64      `json:"min_sizes,omitempty"`
	DefaultMinSize  float64                 `json:"default_min_size,omitempty"`
	Tier1Multiplier float64                 `json:"tier_1_multiplier,omitempty"`
	Tier2Multiplier float64                 `json:"tier_2_multiplier,omitempty"`
	BaseTierVisible bool                    `json:"base_tier_visible,omitempty"`
	Tier1Visible    bool                    `json:"tier_1_visible,omitempty"`
	Tier2Visible    bool                    `json:"tier_2_visible,omitempty"`
	Overrides       []DensityFilterOverride `json:"overrides,omitempty"`
	Classes         []string                `json:"classes,omitempty"`
	HiddenAssets    []string                `json:"hidden_assets,omitempty"`
}

type DensityState struct {
	Exchange   string
	MarketType string
	BaseAsset  string
	Kind       string
	SizeClass  string
	BaseSize   float64
	VolumeUSDT float64
}

func (s DensityState) Modes() uint8 {
	var m uint8
	if s.SizeClass != "" {
		m |= DensityV2
	}
	if s.Kind != "cluster" && s.BaseSize > 0 && s.VolumeUSDT >= s.BaseSize {
		m |= DensityLegacy
	}
	return m
}

type DensityRoute struct {
	Prev *DensityState
	Now  DensityState
}

const (
	DensityLegacy uint8 = 1 << iota
	DensityV2
)

func DensityModeMask(mode string) uint8 {
	switch mode {
	case "legacy":
		return DensityLegacy
	case "v2":
		return DensityV2
	}
	return 0
}

type Filter struct {
	Exchange   string `json:"exchange"`
	MarketType string `json:"market_type"`
}

type Outbound struct {
	Type            string          `json:"type"`
	SubscriptionID  string          `json:"subscription_id,omitempty"`
	SubscriptionIDs []string        `json:"subscription_ids,omitempty"`
	EnteredIDs      []string        `json:"entered_subscription_ids,omitempty"`
	Payload         json.RawMessage `json:"payload"`
}
