package orderbook

type Level struct {
	Price float64
	Qty   float64
}

// BookDelta contains only the price levels changed by a single depth update.
// A bootstrap delta signals that callers should scan the current live book
// instead of applying the delta incrementally.
type BookDelta struct {
	Symbol         string
	ExchangeTimeMs int64
	Bids           []Level
	Asks           []Level
	Bootstrap      bool
}

// BookView exposes a live, read-only view of a synced orderbook during the
// lifetime of a WithBook callback. Callers must not retain or mutate the maps.
type BookView struct {
	Symbol     string
	BidLevels  map[float64]float64
	AskLevels  map[float64]float64
	BestBid    Level
	BestAsk    Level
	HasBestBid bool
	HasBestAsk bool
}

type BookViewProvider interface {
	WithBook(symbol string, fn func(BookView)) bool
}
