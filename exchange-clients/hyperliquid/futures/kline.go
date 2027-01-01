package futures

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"time"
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

const (
	MaxKlines           = 5000
	priceMaxDecimals    = 6
	fundingIntervalHour = time.Hour
)

var klineIntervals = map[string]int64{
	"1m":  60000,
	"3m":  180000,
	"5m":  300000,
	"15m": 900000,
	"30m": 1800000,
	"1h":  3600000,
	"2h":  7200000,
	"4h":  14400000,
	"8h":  28800000,
	"12h": 43200000,
	"1d":  86400000,
}

func IntervalMs(interval string) int64 {
	return klineIntervals[interval]
}

func SupportedInterval(interval string) bool {
	_, ok := klineIntervals[interval]
	return ok
}

func TickSize(szDecimals int) string {
	decimals := priceMaxDecimals - szDecimals
	if decimals <= 0 {
		return "1"
	}
	return strconv.FormatFloat(math.Pow10(-decimals), 'f', decimals, 64)
}

func NextFundingTime(now time.Time) int64 {
	return now.Truncate(fundingIntervalHour).Add(fundingIntervalHour).UnixMilli()
}

func (a *API) FetchKlines(ctx context.Context, symbol, interval string, startMs, endMs int64) ([]Kline, error) {
	if !SupportedInterval(interval) {
		return nil, fmt.Errorf("unsupported interval: %s", interval)
	}
	raw, err := a.post(ctx, map[string]any{
		"type": "candleSnapshot",
		"req": map[string]any{
			"coin":      symbol,
			"interval":  interval,
			"startTime": startMs,
			"endTime":   endMs,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("fetch candles: %w", err)
	}
	return ParseKlines(raw)
}

func ParseKlines(raw []byte) ([]Kline, error) {
	var rows []candleRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("parse candles: %w", err)
	}
	klines := make([]Kline, 0, len(rows))
	for _, row := range rows {
		k, ok := row.toKline()
		if !ok {
			continue
		}
		klines = append(klines, k)
	}
	sort.Slice(klines, func(i, j int) bool { return klines[i].OpenTime < klines[j].OpenTime })
	return klines, nil
}

type candleRow struct {
	OpenTime  int64  `json:"t"`
	CloseTime int64  `json:"T"`
	Symbol    string `json:"s"`
	Interval  string `json:"i"`
	Open      string `json:"o"`
	Close     string `json:"c"`
	High      string `json:"h"`
	Low       string `json:"l"`
	Volume    string `json:"v"`
	Trades    int64  `json:"n"`
}

func (r candleRow) toKline() (Kline, bool) {
	if r.OpenTime <= 0 {
		return Kline{}, false
	}
	k := Kline{OpenTime: r.OpenTime, CloseTime: r.CloseTime}
	fields := []struct {
		raw string
		dst *float64
	}{
		{r.Open, &k.Open},
		{r.High, &k.High},
		{r.Low, &k.Low},
		{r.Close, &k.Close},
		{r.Volume, &k.Volume},
	}
	for _, f := range fields {
		v, err := strconv.ParseFloat(f.raw, 64)
		if err != nil {
			return Kline{}, false
		}
		*f.dst = v
	}
	k.QuoteVolume = QuoteVolume(k)
	return k, true
}

func QuoteVolume(k Kline) float64 {
	return k.Volume * (k.High + k.Low + k.Close) / 3
}
