package spot

type SymbolInfo struct {
	InstID   string
	BaseCcy  string
	QuoteCcy string
	State    string
	TickSz   string
}

type ExchangeInfo struct {
	Symbols []SymbolInfo
}

type Kline struct {
	OpenTime    int64
	Open        float64
	High        float64
	Low         float64
	Close       float64
	Volume      float64
	QuoteVolume float64
	CloseTime   int64
}

type KlineUpdate struct {
	Symbol   string
	Interval string
	Kline    Kline
	IsClosed bool
}

type TickerUpdate struct {
	Symbol        string
	LastPrice     float64
	Volume24hUSDT float64
	Change24hPct  float64
}
