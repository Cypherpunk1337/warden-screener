package spot

type SymbolInfo struct {
	Symbol    string
	BaseCoin  string
	QuoteCoin string
	TickSize  string
	Status    string
}

type ExchangeInfo struct {
	Symbols []SymbolInfo
}

type Level struct {
	Price float64
	Qty   float64
}

type DepthUpdate struct {
	Symbol string
	Action string
	Bids   []Level
	Asks   []Level
	RawBids [][]string
	RawAsks [][]string
	Seq    string
	PSeq   string
	Checksum int32
	Ts     int64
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
