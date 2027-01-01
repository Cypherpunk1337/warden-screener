package futures

type SymbolInfo struct {
	Symbol     string
	BaseCoin   string
	QuoteCoin  string
	SymbolType string
	TickSize   string
	Status     string
}

type ExchangeInfo struct {
	Symbols []SymbolInfo
}

type Level struct {
	Price float64
	Qty   float64
}

type DepthUpdate struct {
	Symbol  string
	Action  string
	Bids    []Level
	Asks    []Level
	RawBids [][]string
	RawAsks [][]string
	Seq     string
	Checksum int32
	Ts      int64
}

type TickerUpdate struct {
	Symbol      string
	QuoteVolume float64
}

type MarketTicker struct {
	Symbol      string
	LastPrice   float64
	QuoteVolume float64
	Change24h   float64
}

type FundingRate struct {
	Symbol          string
	Rate            float64
	IntervalHours   int
	NextFundingTime int64
}
