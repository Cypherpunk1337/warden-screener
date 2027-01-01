package futures

import "time"

type Level struct {
	Price float64
	Qty   float64
}

type SymbolInfo struct {
	Symbol       string
	TickSize     string
	Status       string
	ContractType string
	BaseAsset    string
	QuoteAsset   string
}

type ExchangeInfo struct {
	Symbols []SymbolInfo
}

type DepthSnapshot struct {
	LastUpdateID int64
	Bids         []Level
	Asks         []Level
}

type DepthUpdate struct {
	Symbol      string
	Bids        []Level
	Asks        []Level
	Timestamp   time.Time
	FirstID     int64
	FinalID     int64
	PrevFinalID int64
}

type Ticker24h struct {
	Symbol             string
	PriceChange        float64
	PriceChangePercent float64
	LastPrice          float64
	QuoteVolume        float64
}

type TickerUpdate struct {
	Symbol             string
	PriceChange        float64
	PriceChangePercent float64
	LastPrice          float64
	QuoteVolume        float64
}
