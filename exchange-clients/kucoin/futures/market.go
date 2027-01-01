package futures

import (
	"context"
	"encoding/json"
	"fmt"

	"warden/exchange-clients/kucoin"
)

type MarketTicker struct {
	Symbol      string
	LastPrice   float64
	QuoteVolume float64
	Change24h   float64
}

func (a *API) FetchMarketTickers(ctx context.Context) ([]MarketTicker, error) {
	raw, err := a.get(ctx, a.baseURL+"/api/v1/contracts/active", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch contracts: %w", err)
	}
	return ParseMarketTickers(raw)
}

func ParseMarketTickers(raw []byte) ([]MarketTicker, error) {
	data, err := kucoin.UnwrapResponse(raw)
	if err != nil {
		return nil, err
	}
	var contracts []struct {
		Symbol       string  `json:"symbol"`
		LastPrice    float64 `json:"lastTradePrice"`
		TurnoverOf24 float64 `json:"turnoverOf24h"`
		PriceChgPct  float64 `json:"priceChgPct"`
	}
	if err := json.Unmarshal(data, &contracts); err != nil {
		return nil, fmt.Errorf("parse contracts: %w", err)
	}
	tickers := make([]MarketTicker, 0, len(contracts))
	for _, c := range contracts {
		tickers = append(tickers, MarketTicker{Symbol: c.Symbol, LastPrice: c.LastPrice, QuoteVolume: c.TurnoverOf24, Change24h: c.PriceChgPct})
	}
	return tickers, nil
}
