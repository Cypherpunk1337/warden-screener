package detector

import "time"

type Side string

const (
	SideSupport    Side = "support"
	SideResistance Side = "resistance"
)

type Candle struct {
	OpenTime time.Time
	High     float64
	Low      float64
	Close    float64
}

type PivotPoint struct {
	Side           Side
	Price          float64
	CandleIndex    int
	CandleOpenTime time.Time
}
