package futures

type SymbolInfo struct {
	Symbol     string
	Base       string
	TickSize   string
	Status     string
	Multiplier string
}

type ExchangeInfo struct {
	Symbols []SymbolInfo
}

type Level struct {
	Price float64
	Qty   float64
}

type DepthSnapshot struct {
	Sequence int64
	Bids     []Level
	Asks     []Level
}

type DepthUpdate struct {
	Symbol    string
	Sequence  int64
	Bids      []Level
	Asks      []Level
	Timestamp int64
}
