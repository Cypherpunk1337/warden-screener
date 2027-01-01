package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"warden/services/metrics/internal/config"
)

var coldStartClient = &http.Client{Transport: &http.Transport{DisableCompression: true}}

type candleColumns struct {
	OpenTime           []int64    `json:"open_time"`
	CloseTime          []int64    `json:"close_time"`
	Open               []float64  `json:"open"`
	High               []float64  `json:"high"`
	Low                []float64  `json:"low"`
	Close              []float64  `json:"close"`
	VolumeUSDT         []float64  `json:"volume_usdt"`
	TradeCount         []*int64   `json:"trade_count"`
	TakerBuyVolumeUSDT []*float64 `json:"taker_buy_volume_usdt"`
}

type candlesBatchRequest struct {
	Interval string   `json:"interval"`
	Limit    int      `json:"limit"`
	Symbols  []string `json:"symbols"`
}

func fetchCandlesColumns(ctx context.Context, candlesAPIURL, exchange, marketType string, symbols []string, limit int) (map[string][]candleResponse, error) {
	body, err := json.Marshal(candlesBatchRequest{Interval: "1m", Limit: limit, Symbols: symbols})
	if err != nil {
		return nil, err
	}
	url := fmt.Sprintf("%s/api/v1/candles/%s/%s/batch/columns", candlesAPIURL, exchange, marketType)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := coldStartClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	var columns map[string]candleColumns
	if err := json.NewDecoder(resp.Body).Decode(&columns); err != nil {
		return nil, err
	}
	result := make(map[string][]candleResponse, len(columns))
	for symbol, cols := range columns {
		n := len(cols.OpenTime)
		if len(cols.CloseTime) != n || len(cols.Open) != n || len(cols.High) != n || len(cols.Low) != n || len(cols.Close) != n ||
			len(cols.VolumeUSDT) != n || len(cols.TradeCount) != n || len(cols.TakerBuyVolumeUSDT) != n {
			return nil, fmt.Errorf("inconsistent columns for %s", symbol)
		}
		candles := make([]candleResponse, n)
		for i := range candles {
			candles[i] = candleResponse{
				Symbol:             symbol,
				OpenTime:           cols.OpenTime[i],
				CloseTime:          cols.CloseTime[i],
				Open:               cols.Open[i],
				High:               cols.High[i],
				Low:                cols.Low[i],
				Close:              cols.Close[i],
				VolumeUSDT:         cols.VolumeUSDT[i],
				TradeCount:         cols.TradeCount[i],
				TakerBuyVolumeUSDT: cols.TakerBuyVolumeUSDT[i],
			}
		}
		result[symbol] = candles
	}
	return result, nil
}

func forEachColdStartCandles(ctx context.Context, cfg config.Config, symbols []string, limit int, fn func(symbol string, candles []candleResponse)) {
	for i := 0; i < len(symbols); i += cfg.ColdStartBatchSymbols {
		chunk := symbols[i:min(i+cfg.ColdStartBatchSymbols, len(symbols))]
		bySymbol, err := fetchCandlesColumns(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, chunk, limit)
		if err != nil {
			slog.Warn("cold start batch fetch failed, falling back to per symbol", "symbols", len(chunk), "error", err)
			for _, symbol := range chunk {
				fn(symbol, fetchCandles(ctx, cfg.CandlesAPIURL, cfg.Exchange, cfg.MarketType, symbol, limit))
			}
			continue
		}
		for _, symbol := range chunk {
			fn(symbol, bySymbol[symbol])
		}
	}
}
