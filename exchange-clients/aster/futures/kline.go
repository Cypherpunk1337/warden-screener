package futures

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
)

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

type KlineUpdate struct {
	Symbol   string
	Interval string
	Kline    Kline
	IsClosed bool
}

func (c *API) FetchKlines(ctx context.Context, symbol, interval string, limit int, endTime *int64) ([]Kline, error) {
	params := map[string]string{
		"symbol":   symbol,
		"interval": interval,
		"limit":    strconv.Itoa(limit),
	}
	if endTime != nil {
		params["endTime"] = strconv.FormatInt(*endTime, 10)
	}

	raw, err := c.get(ctx, c.baseURL+"/fapi/v1/klines", params)
	if err != nil {
		return nil, fmt.Errorf("fetch klines %s: %w", symbol, err)
	}
	klines, err := ParseKlines(raw)
	if err != nil {
		return nil, fmt.Errorf("parse klines %s: %w", symbol, err)
	}
	return klines, nil
}

func ParseKlines(data []byte) ([]Kline, error) {
	var rows [][]json.RawMessage
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	klines := make([]Kline, 0, len(rows))
	for _, row := range rows {
		if len(row) < 8 {
			return nil, fmt.Errorf("kline row has %d fields", len(row))
		}
		k, err := parseKlineRow(row)
		if err != nil {
			return nil, err
		}
		klines = append(klines, k)
	}
	return klines, nil
}

func parseKlineRow(row []json.RawMessage) (Kline, error) {
	var k Kline
	if err := json.Unmarshal(row[0], &k.OpenTime); err != nil {
		return Kline{}, fmt.Errorf("open time: %w", err)
	}
	if err := json.Unmarshal(row[6], &k.CloseTime); err != nil {
		return Kline{}, fmt.Errorf("close time: %w", err)
	}
	fields := []struct {
		raw json.RawMessage
		dst *float64
	}{
		{row[1], &k.Open},
		{row[2], &k.High},
		{row[3], &k.Low},
		{row[4], &k.Close},
		{row[5], &k.Volume},
		{row[7], &k.QuoteVolume},
	}
	for _, f := range fields {
		v, err := parseFlexFloat(f.raw)
		if err != nil {
			return Kline{}, err
		}
		*f.dst = v
	}
	if len(row) > 8 {
		_ = json.Unmarshal(row[8], &k.TradeCount)
	}
	if len(row) > 10 {
		k.TakerBuyQuoteVolume, _ = parseFlexFloat(row[10])
	}
	return k, nil
}

func parseFlexFloat(raw json.RawMessage) (float64, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strconv.ParseFloat(s, 64)
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err != nil {
		return 0, err
	}
	return f, nil
}
