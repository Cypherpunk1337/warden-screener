package spot

type SymbolInfo struct {
	Symbol   string
	Base     string
	Quote    string
	TickSize string
	Trading  bool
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
	Symbol        string
	SequenceStart int64
	SequenceEnd   int64
	Bids          []Level
	Asks          []Level
}
