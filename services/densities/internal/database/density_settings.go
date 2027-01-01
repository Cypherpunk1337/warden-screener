package database

import (
	"encoding/json"

	"github.com/google/uuid"
)

const (
	DensityModeLegacy = "legacy"
	DensityModeV2     = "v2"
)

type DensitySymbolOverride struct {
	BaseAsset       string   `json:"base_asset"`
	Visible         bool     `json:"visible"`
	MinSizeSpot     float64  `json:"min_size_spot"`
	MinSizeFutures  float64  `json:"min_size_futures"`
	Exchanges       []string `json:"exchanges"`
	Tier1Multiplier *float64 `json:"tier_1_multiplier,omitempty"`
	Tier2Multiplier *float64 `json:"tier_2_multiplier,omitempty"`
}

func (o *DensitySymbolOverride) UnmarshalJSON(data []byte) error {
	type alias DensitySymbolOverride
	aux := struct {
		*alias
		MinSize *float64 `json:"min_size"`
	}{alias: (*alias)(o)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if aux.MinSize != nil {
		if o.MinSizeSpot == 0 {
			o.MinSizeSpot = *aux.MinSize
		}
		if o.MinSizeFutures == 0 {
			o.MinSizeFutures = *aux.MinSize
		}
	}
	return nil
}

type LegacyDensitySettings struct {
	UserID               uuid.UUID
	TgEnabled            bool
	BaseTierTgEnabled    bool
	Tier1TgEnabled       bool
	Tier2TgEnabled       bool
	ApproachTgEnabled    bool
	ErosionTgEnabled     bool
	BaseTierVisible      bool
	Tier1Visible         bool
	Tier2Visible         bool
	Tier1Multiplier      float64
	Tier2Multiplier      float64
	SelectedExchanges    []string
	MinSizes             map[string]float64
	Overrides            []DensitySymbolOverride
	DistanceLimitPercent float64
	MinLifetimeSeconds   int
	Colors               map[string]string
	DensitiesPerSide     int
}

type V2DensitySettings struct {
	UserID               uuid.UUID
	TgEnabled            bool
	SmallTgEnabled       bool
	MediumTgEnabled      bool
	LargeTgEnabled       bool
	ApproachTgEnabled    bool
	ErosionTgEnabled     bool
	SmallVisible         bool
	MediumVisible        bool
	LargeVisible         bool
	SelectedExchanges    []string
	HiddenAssets         []string
	MinSize              float64
	DistanceLimitPercent float64
	MinLifetimeSeconds   int
	Colors               map[string]string
	DensitiesPerSide     int
}
