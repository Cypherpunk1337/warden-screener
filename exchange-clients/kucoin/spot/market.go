package spot

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"warden/exchange-clients/kucoin"
)

type MarketTicker struct {
	Symbol      string
	LastPrice   float64
	QuoteVolume float64
	Change24h   float64
}

func (a *API) FetchMarketTickers(ctx context.Context) ([]MarketTicker, error) {
	raw, err := a.get(ctx, a.baseURL+"/api/v1/market/allTickers", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch tickers: %w", err)
	}
	return ParseMarketTickers(raw)
}

func ParseMarketTickers(raw []byte) ([]MarketTicker, error) {
	data, err := kucoin.UnwrapResponse(raw)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Ticker []struct {
			Symbol     string `json:"symbol"`
			Last       string `json:"last"`
			VolValue   string `json:"volValue"`
			ChangeRate string `json:"changeRate"`
		} `json:"ticker"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("parse tickers: %w", err)
	}
	tickers := make([]MarketTicker, 0, len(payload.Ticker))
	for _, t := range payload.Ticker {
		last, err := strconv.ParseFloat(t.Last, 64)
		if err != nil {
			continue
		}
		volume, err := strconv.ParseFloat(t.VolValue, 64)
		if err != nil {
			continue
		}
		change, err := strconv.ParseFloat(t.ChangeRate, 64)
		if err != nil {
			continue
		}
		tickers = append(tickers, MarketTicker{Symbol: t.Symbol, LastPrice: last, QuoteVolume: volume, Change24h: change})
	}
	return tickers, nil
}
