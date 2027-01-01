package poller

type EventType string

const (
	EventListed            EventType = "listed"
	EventDelisted          EventType = "delisted"
	EventTickSizeChanged   EventType = "tick_size_changed"
	EventStatusChanged     EventType = "status_changed"
	EventMultiplierChanged EventType = "multiplier_changed"
	EventFuturesChanged    EventType = "futures_changed"
)

type SymbolEvent struct {
	Exchange         string    `json:"exchange"`
	MarketType       string    `json:"market_type"`
	Symbol           string    `json:"symbol"`
	BaseAsset        string    `json:"base_asset"`
	Status           string    `json:"status"`
	TickSize         string    `json:"tick_size"`
	EventType        EventType `json:"event_type"`
	QuantoMultiplier string    `json:"quanto_multiplier,omitempty"`
	Multiplier       string    `json:"multiplier,omitempty"`
	HasFutures       bool      `json:"has_futures,omitempty"`
}
