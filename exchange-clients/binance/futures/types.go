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

type Kline struct {
	OpenTime            int64
	Open                float64
	High                float64
	Low                 float64
	Close               float64
	Volume              float64
	QuoteVolume         float64
	CloseTime           int64
	TradeCount          int64
	TakerBuyQuoteVolume float64
}

type AggTrade struct {
	Symbol       string
	Price        float64
	Qty          float64
	NominalQty   float64
	Timestamp    time.Time
	IsBuyer      bool
	FirstTradeID int64
	LastTradeID  int64
}

type KlineUpdate struct {
	Symbol   string
	Interval string
	Kline    Kline
	IsClosed bool
}

type TickerUpdate struct {
	Symbol             string
	PriceChange        float64
	PriceChangePercent float64
	LastPrice          float64
	QuoteVolume        float64
	TradeCount24h      int64
}

type Ticker24h struct {
	Symbol             string
	PriceChange        float64
	PriceChangePercent float64
	LastPrice          float64
	QuoteVolume        float64
}

type ContractInfo struct {
	Symbol       string
	ContractType string
	Status       string
}

type FundingUpdate struct {
	Symbol          string
	Rate            float64
	NextFundingTime int64
}
