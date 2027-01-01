package futures

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"

	"warden/exchange-clients/kucoin"
)

type Kline struct {
	OpenTime    int64
	CloseTime   int64
	Open        float64
	High        float64
	Low         float64
	Close       float64
	Volume      float64
	QuoteVolume float64
}

type KlineUpdate struct {
	Symbol   string
	Interval string
	Kline    Kline
	IsClosed bool
}

const TradeType = "FUTURES"

var klineIntervals = map[string]struct {
	name        string
	granularity string
	ms          int64
}{
	"1m":  {"1min", "1", 60000},
	"5m":  {"5min", "5", 300000},
	"15m": {"15min", "15", 900000},
	"30m": {"30min", "30", 1800000},
	"1h":  {"1hour", "60", 3600000},
	"2h":  {"2hour", "120", 7200000},
	"4h":  {"4hour", "240", 14400000},
	"8h":  {"8hour", "480", 28800000},
	"12h": {"12hour", "720", 43200000},
	"1d":  {"1day", "1440", 86400000},
}

func IntervalMs(interval string) int64 {
	return klineIntervals[interval].ms
}

func IntervalName(interval string) string {
	return klineIntervals[interval].name
}

func KlinesPath(symbol, interval string, startAtSec, endAtSec int64) (string, error) {
	iv, ok := klineIntervals[interval]
	if !ok {
		return "", fmt.Errorf("unsupported interval: %s", interval)
	}
	query := url.Values{
		"symbol":      {symbol},
		"granularity": {iv.granularity},
	}
	if startAtSec > 0 {
		query.Set("from", strconv.FormatInt(startAtSec*1000, 10))
	}
	if endAtSec > 0 {
		query.Set("to", strconv.FormatInt(endAtSec*1000, 10))
	}
	return "/api/v1/kline/query?" + query.Encode(), nil
}

func (a *API) FetchKlines(ctx context.Context, symbol, interval string, startAtSec, endAtSec int64) ([]Kline, error) {
	path, err := KlinesPath(symbol, interval, startAtSec, endAtSec)
	if err != nil {
		return nil, err
	}
	raw, err := a.get(ctx, a.baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("fetch klines %s: %w", symbol, err)
	}
	return ParseKlines(raw, interval)
}

func ParseKlines(raw []byte, interval string) ([]Kline, error) {
	ms := IntervalMs(interval)
	if ms == 0 {
		return nil, fmt.Errorf("unsupported interval: %s", interval)
	}
	data, err := kucoin.UnwrapResponse(raw)
	if err != nil {
		return nil, err
	}
	var rows [][]json.RawMessage
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	klines := make([]Kline, 0, len(rows))
	for _, row := range rows {
		k, err := parseKlineRow(row, ms)
		if err != nil {
			return nil, err
		}
		klines = append(klines, k)
	}
	sort.Slice(klines, func(i, j int) bool { return klines[i].OpenTime < klines[j].OpenTime })
	return klines, nil
}

func parseKlineRow(row []json.RawMessage, intervalMs int64) (Kline, error) {
	if len(row) < 7 {
		return Kline{}, fmt.Errorf("kline row has %d fields", len(row))
	}
	openMsRaw, err := parseFlexFloat(row[0])
	if err != nil || openMsRaw <= 0 {
		return Kline{}, fmt.Errorf("invalid kline time %s", row[0])
	}
	var values [6]float64
	for i := range values {
		v, err := parseFlexFloat(row[i+1])
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return Kline{}, fmt.Errorf("invalid kline value %s", row[i+1])
		}
		values[i] = v
	}
	openMs := int64(openMsRaw)
	return Kline{
		OpenTime:    openMs,
		CloseTime:   openMs + intervalMs - 1,
		Open:        values[0],
		High:        values[1],
		Low:         values[2],
		Close:       values[3],
		Volume:      values[4],
		QuoteVolume: values[5],
	}, nil
}

func parseFlexFloat(raw json.RawMessage) (float64, error) {
	if len(raw) > 0 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return 0, err
		}
		return strconv.ParseFloat(s, 64)
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err != nil {
		return 0, err
	}
	return f, nil
}
