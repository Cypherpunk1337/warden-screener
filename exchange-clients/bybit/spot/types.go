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
	Symbol    string
	Type      string
	Bids      []Level
	Asks      []Level
	UpdateID  int64
	Timestamp int64
}

type TickerUpdate struct {
	Symbol       string
	LastPrice    float64
	Turnover24h  float64
	Price24hPcnt float64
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
