package spot

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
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

type klineData struct {
	Time   json.Number `json:"t"`
	Open   string      `json:"o"`
	High   string      `json:"h"`
	Low    string      `json:"l"`
	Close  string      `json:"c"`
	Volume json.Number `json:"v"`
	Amount json.Number `json:"a"`
	Sum    json.Number `json:"sum"`
	Name   string      `json:"n"`
	Closed bool        `json:"w"`
}

func IntervalMs(interval string) int64 {
	switch interval {
	case "10s":
		return 10000
	case "1m":
		return 60000
	case "5m":
		return 300000
	case "15m":
		return 900000
	case "30m":
		return 1800000
	case "1h":
		return 3600000
	case "4h":
		return 14400000
	case "8h":
		return 28800000
	case "1d":
		return 86400000
	case "7d":
		return 604800000
	}
	return 0
}

func parseKline(row klineData, intervalMs int64) (Kline, error) {
	ts, err := row.Time.Int64()
	if err != nil || ts <= 0 {
		return Kline{}, fmt.Errorf("invalid candle time: %s", row.Time)
	}
	raw := []string{row.Open, row.High, row.Low, row.Close, row.Amount.String(), row.Volume.String()}
	values := make([]float64, len(raw))
	for i, v := range raw {
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return Kline{}, fmt.Errorf("invalid candle value: %q", v)
		}
		values[i] = n
	}
	if values[0] <= 0 || values[1] < values[2] || values[0] < values[2] || values[0] > values[1] || values[3] < values[2] || values[3] > values[1] || values[4] < 0 || values[5] < 0 {
		return Kline{}, fmt.Errorf("invalid candle OHLCV")
	}
	return Kline{OpenTime: ts * 1000, CloseTime: ts*1000 + intervalMs - 1, Open: values[0], High: values[1], Low: values[2], Close: values[3], Volume: values[4], QuoteVolume: values[5]}, nil
}

func ParseKlines(data []byte, interval string) ([]Kline, error) {
	ms := IntervalMs(interval)
	if ms == 0 {
		return nil, fmt.Errorf("unsupported interval: %s", interval)
	}
	var raw [][]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	rows := make([]klineData, 0, len(raw))
	for _, r := range raw {
		if len(r) < 7 {
			return nil, fmt.Errorf("short candle row")
		}
		rows = append(rows, klineData{Time: json.Number(r[0]), Volume: json.Number(r[1]), Close: r[2], High: r[3], Low: r[4], Open: r[5], Amount: json.Number(r[6])})
	}
	result := make([]Kline, 0, len(rows))
	for _, row := range rows {

		k, err := parseKline(row, ms)
		if err != nil {
			return nil, err
		}
		result = append(result, k)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].OpenTime > result[j].OpenTime })
	return result, nil
}
