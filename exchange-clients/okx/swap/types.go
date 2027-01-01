package swap

import "time"

type SymbolInfo struct {
	InstID     string
	InstFamily string
	SettleCcy  string
	CtType     string
	State      string
	TickSz     string
	CtVal      string
}

type ExchangeInfo struct {
	Symbols []SymbolInfo
}

type Trade struct {
	Symbol    string
	Price     float64
	Qty       float64
	Side      string
	Count     int
	Timestamp time.Time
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

type FundingUpdate struct {
	Symbol          string
	Rate            float64
	NextFundingTime int64
}
