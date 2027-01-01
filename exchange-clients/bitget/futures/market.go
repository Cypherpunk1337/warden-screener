package futures

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
)

func (a *API) FetchMarketTickers(ctx context.Context) ([]MarketTicker, error) {
	raw, err := a.get(ctx, a.baseURL+"/api/v2/mix/market/tickers", map[string]string{"productType": "USDT-FUTURES"})
	if err != nil {
		return nil, fmt.Errorf("fetch tickers: %w", err)
	}
	return ParseMarketTickers(raw)
}

func ParseMarketTickers(raw []byte) ([]MarketTicker, error) {
	var resp response[[]marketTickerInfo]
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("parse tickers: %w", err)
	}
	if resp.Code != "00000" {
		return nil, fmt.Errorf("bitget api error: %s %s", resp.Code, resp.Msg)
	}
	tickers := make([]MarketTicker, 0, len(resp.Data))
	for _, t := range resp.Data {
		last, err := strconv.ParseFloat(t.LastPr, 64)
		if err != nil {
			continue
		}
		volume, err := strconv.ParseFloat(t.QuoteVolume, 64)
		if err != nil {
			continue
		}
		change, err := strconv.ParseFloat(t.Change24h, 64)
		if err != nil {
			continue
		}
		tickers = append(tickers, MarketTicker{Symbol: t.Symbol, LastPrice: last, QuoteVolume: volume, Change24h: change})
	}
	return tickers, nil
}

func (a *API) FetchFundingRates(ctx context.Context) ([]FundingRate, error) {
	raw, err := a.get(ctx, a.baseURL+"/api/v2/mix/market/current-fund-rate", map[string]string{"productType": "USDT-FUTURES"})
	if err != nil {
		return nil, fmt.Errorf("fetch funding rates: %w", err)
	}
	return ParseFundingRates(raw)
}

func ParseFundingRates(raw []byte) ([]FundingRate, error) {
	var resp response[[]fundingRateInfo]
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("parse funding rates: %w", err)
	}
	if resp.Code != "00000" {
		return nil, fmt.Errorf("bitget api error: %s %s", resp.Code, resp.Msg)
	}
	rates := make([]FundingRate, 0, len(resp.Data))
	for _, r := range resp.Data {
		rate, err := strconv.ParseFloat(r.FundingRate, 64)
		if err != nil {
			continue
		}
		next, err := strconv.ParseInt(r.NextUpdate, 10, 64)
		if err != nil {
			continue
		}
		interval, err := strconv.Atoi(r.FundingRateInterval)
		if err != nil {
			continue
		}
		rates = append(rates, FundingRate{Symbol: r.Symbol, Rate: rate, IntervalHours: interval, NextFundingTime: next})
	}
	return rates, nil
}

type marketTickerInfo struct {
	Symbol      string `json:"symbol"`
	LastPr      string `json:"lastPr"`
	QuoteVolume string `json:"quoteVolume"`
	Change24h   string `json:"change24h"`
}

type fundingRateInfo struct {
	Symbol              string `json:"symbol"`
	FundingRate         string `json:"fundingRate"`
	FundingRateInterval string `json:"fundingRateInterval"`
	NextUpdate          string `json:"nextUpdate"`
}
