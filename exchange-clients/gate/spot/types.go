package spot

type SymbolInfo struct {
	Symbol   string
	Base     string
	Quote    string
	TickSize string
	Status   string
}

type ExchangeInfo struct {
	Symbols []SymbolInfo
}

type Level struct {
	Price float64
	Qty   float64
}

type DepthUpdate struct {
	Symbol   string
	Full     bool
	Bids     []Level
	Asks     []Level
	UpdateID int64
	Ts       int64
}

type TickerUpdate struct {
	Symbol       string
	QuoteVolume  float64
	LastPrice    float64
	Change24hPct float64
}
