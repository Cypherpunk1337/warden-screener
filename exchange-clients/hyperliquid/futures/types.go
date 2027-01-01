package futures

const (
	StatusTrading  = "TRADING"
	StatusDelisted = "DELISTED"
)

type SymbolInfo struct {
	Symbol     string
	Base       string
	TickSize   string
	Status     string
	SzDecimals int
}

type ExchangeInfo struct {
	Symbols []SymbolInfo
}

type MarketTicker struct {
	Symbol      string
	LastPrice   float64
	QuoteVolume float64
	Change24h   float64
}

type FundingUpdate struct {
	Symbol          string
	Rate            float64
	NextFundingTime int64
}
