package density

type Side string

const (
	Bid Side = "bid"
	Ask Side = "ask"
)

type State string

const (
	Candidate   State = "candidate"
	Confirmed   State = "confirmed"
	Disappeared State = "disappeared"
)

type EventType string

const (
	Appeared         EventType = "appeared"
	Updated          EventType = "updated"
	EventDisappeared EventType = "disappeared"
	Approach         EventType = "approach"
	Erosion          EventType = "erosion"
)

type SizeClass string

const (
	SizeSmall  SizeClass = "small"
	SizeMedium SizeClass = "medium"
	SizeLarge  SizeClass = "large"
)

type eatenSample struct {
	ts   float64
	usdt float64
}

type TrackedDensity struct {
	Symbol     string
	Price      float64
	VolumeUSDT float64
	Side       Side
	State      State
	BaseSize   float64
	AvgLevel   float64
	SizeClass  SizeClass
	InV2       bool
	CrossedAt  [10]float64
	LastSeen   float64
	ConfirmAt  float64

	peakVolumeUSDT      float64
	publishedVolumeUSDT float64
	recentTrades        []eatenSample
	eroded              bool
}

func (td *TrackedDensity) ContinuitySeconds(now float64) float64 {
	return now - td.CrossedAt[0]
}

type DensityEvent struct {
	Exchange        string         `json:"exchange"`
	MarketType      string         `json:"market_type"`
	Symbol          string         `json:"symbol"`
	BaseAsset       string         `json:"base_asset"`
	Side            Side           `json:"side"`
	Price           float64        `json:"price"`
	VolumeUSDT      float64        `json:"volume_usdt"`
	EventType       EventType      `json:"event_type"`
	BaseSize        float64        `json:"base_size"`
	SizeClass       SizeClass      `json:"size_class"`
	AvgLevelUSDT    float64        `json:"avg_level_usdt"`
	Ratio           float64        `json:"ratio"`
	Crossed1xAt     float64        `json:"crossed_1x_at"`
	Crossed2xAt     float64        `json:"crossed_2x_at,omitempty"`
	Crossed3xAt     float64        `json:"crossed_3x_at,omitempty"`
	Crossed4xAt     float64        `json:"crossed_4x_at,omitempty"`
	Crossed5xAt     float64        `json:"crossed_5x_at,omitempty"`
	Crossed6xAt     float64        `json:"crossed_6x_at,omitempty"`
	Crossed7xAt     float64        `json:"crossed_7x_at,omitempty"`
	Crossed8xAt     float64        `json:"crossed_8x_at,omitempty"`
	Crossed9xAt     float64        `json:"crossed_9x_at,omitempty"`
	Crossed10xAt    float64        `json:"crossed_10x_at,omitempty"`
	MidPrice        float64        `json:"mid_price"`
	DistancePercent float64        `json:"distance_percent"`
	Kind            string         `json:"kind,omitempty"`
	ClusterID       string         `json:"cluster_id,omitempty"`
	PriceFrom       float64        `json:"price_from,omitempty"`
	PriceTo         float64        `json:"price_to,omitempty"`
	Levels          []ClusterLevel `json:"levels,omitempty"`
}

const KindCluster = "cluster"

func eventFromTracked(td *TrackedDensity) DensityEvent {
	ratio := 0.0
	if td.AvgLevel > 0 {
		ratio = td.VolumeUSDT / td.AvgLevel
	}
	return DensityEvent{
		Symbol:       td.Symbol,
		Side:         td.Side,
		Price:        td.Price,
		VolumeUSDT:   td.VolumeUSDT,
		BaseSize:     td.BaseSize,
		SizeClass:    td.SizeClass,
		AvgLevelUSDT: td.AvgLevel,
		Ratio:        ratio,
		Crossed1xAt:  td.CrossedAt[0],
		Crossed2xAt:  td.CrossedAt[1],
		Crossed3xAt:  td.CrossedAt[2],
		Crossed4xAt:  td.CrossedAt[3],
		Crossed5xAt:  td.CrossedAt[4],
		Crossed6xAt:  td.CrossedAt[5],
		Crossed7xAt:  td.CrossedAt[6],
		Crossed8xAt:  td.CrossedAt[7],
		Crossed9xAt:  td.CrossedAt[8],
		Crossed10xAt: td.CrossedAt[9],
	}
}
