package futures

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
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

type klineInterval struct {
	channel     string
	granularity string
	ms          int64
}

var klineIntervals = map[string]klineInterval{
	"1m":  {"candle1m", "1m", 60000},
	"5m":  {"candle5m", "5m", 300000},
	"15m": {"candle15m", "15m", 900000},
	"30m": {"candle30m", "30m", 1800000},
	"1h":  {"candle1H", "1H", 3600000},
	"4h":  {"candle4H", "4H", 14400000},
	"1d":  {"candle1Dutc", "1Dutc", 86400000},
}

func IntervalMs(interval string) int64 {
	return klineIntervals[interval].ms
}

func KlinesPath(symbol, interval string, limit int, endTime *int64) (string, error) {
	iv, ok := klineIntervals[interval]
	if !ok {
		return "", fmt.Errorf("unsupported interval: %s", interval)
	}
	path := "/api/v2/mix/market/candles?productType=usdt-futures&symbol=" + url.QueryEscape(symbol) + "&granularity=" + iv.granularity + "&limit=" + strconv.Itoa(limit)
	if endTime != nil {
		path += "&endTime=" + strconv.FormatInt(*endTime, 10)
	}
	return path, nil
}

func (a *API) FetchKlines(ctx context.Context, symbol, interval string, limit int, endTime *int64) ([]Kline, error) {
	path, err := KlinesPath(symbol, interval, limit, endTime)
	if err != nil {
		return nil, err
	}
	raw, err := a.get(ctx, a.baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("fetch klines %s: %w", symbol, err)
	}
	return ParseKlines(raw, interval)
}

func ParseKlines(data []byte, interval string) ([]Kline, error) {
	ms := IntervalMs(interval)
	if ms == 0 {
		return nil, fmt.Errorf("unsupported interval: %s", interval)
	}
	var resp response[[][]string]
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, err
	}
	if resp.Code != "00000" {
		return nil, fmt.Errorf("bitget api error: %s %s", resp.Code, resp.Msg)
	}
	klines := make([]Kline, 0, len(resp.Data))
	for _, row := range resp.Data {
		k, err := parseKlineFields(row, ms)
		if err != nil {
			return nil, err
		}
		klines = append(klines, k)
	}
	return klines, nil
}

func parseKlineFields(row []string, intervalMs int64) (Kline, error) {
	if len(row) < 7 {
		return Kline{}, fmt.Errorf("kline row has %d fields", len(row))
	}
	openTime, err := strconv.ParseInt(row[0], 10, 64)
	if err != nil || openTime <= 0 {
		return Kline{}, fmt.Errorf("invalid kline open time %q", row[0])
	}
	var values [6]float64
	for i := range values {
		v, err := strconv.ParseFloat(row[i+1], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return Kline{}, fmt.Errorf("invalid kline value %q", row[i+1])
		}
		values[i] = v
	}
	return Kline{
		OpenTime:    openTime,
		CloseTime:   openTime + intervalMs - 1,
		Open:        values[0],
		High:        values[1],
		Low:         values[2],
		Close:       values[3],
		Volume:      values[4],
		QuoteVolume: values[5],
	}, nil
}

type klineMessage struct {
	Action string     `json:"action"`
	Arg    klineArg   `json:"arg"`
	Data   [][]string `json:"data"`
}

type klineArg struct {
	Channel string `json:"channel"`
	InstId  string `json:"instId"`
}

var (
	klineActionKey  = []byte(`"action":"`)
	klineChannelKey = []byte(`"channel":"`)
	klineInstIdKey  = []byte(`"instId":"`)
	klineDataKey    = []byte(`"data":[`)
)

func decodeKlineMessage(data []byte) (klineMessage, bool) {
	if msg, ok := decodeKlineMessageFast(data); ok {
		return msg, true
	}
	var msg klineMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return klineMessage{}, false
	}
	if msg.Action == "snapshot" && len(msg.Data) > 1 {
		msg.Data = msg.Data[len(msg.Data)-1:]
	}
	return msg, true
}

func decodeKlineMessageFast(data []byte) (klineMessage, bool) {
	action, ok := stringValue(data, klineActionKey)
	if !ok || (action != "update" && action != "snapshot") {
		return klineMessage{}, false
	}
	channel, ok := stringValue(data, klineChannelKey)
	if !ok {
		return klineMessage{}, false
	}
	instId, ok := stringValue(data, klineInstIdKey)
	if !ok {
		return klineMessage{}, false
	}
	start := bytes.Index(data, klineDataKey)
	if start < 0 {
		return klineMessage{}, false
	}
	body := data[start+len(klineDataKey):]
	end := bytes.Index(body, []byte("]]"))
	if end < 0 {
		return klineMessage{}, false
	}
	body = body[:end+1]
	if action == "snapshot" {
		last := bytes.LastIndex(body, []byte(`["`))
		if last < 0 {
			return klineMessage{}, false
		}
		body = body[last:]
	}
	var rows [][]string
	for len(body) > 0 {
		row, rest, ok := parseRow(body)
		if !ok {
			return klineMessage{}, false
		}
		rows = append(rows, row)
		if len(rest) == 0 {
			break
		}
		if rest[0] != ',' {
			return klineMessage{}, false
		}
		body = rest[1:]
	}
	return klineMessage{Action: action, Arg: klineArg{Channel: channel, InstId: instId}, Data: rows}, true
}

func stringValue(data, key []byte) (string, bool) {
	i := bytes.Index(data, key)
	if i < 0 {
		return "", false
	}
	rest := data[i+len(key):]
	end := bytes.IndexByte(rest, '"')
	if end < 0 || bytes.IndexByte(rest[:end], '\\') >= 0 {
		return "", false
	}
	return string(rest[:end]), true
}

func parseRow(body []byte) ([]string, []byte, bool) {
	if len(body) < 2 || body[0] != '[' {
		return nil, nil, false
	}
	row := make([]string, 0, 8)
	i := 1
	for {
		if i >= len(body) || body[i] != '"' {
			return nil, nil, false
		}
		end := bytes.IndexByte(body[i+1:], '"')
		if end < 0 {
			return nil, nil, false
		}
		field := body[i+1 : i+1+end]
		if bytes.IndexByte(field, '\\') >= 0 {
			return nil, nil, false
		}
		row = append(row, string(field))
		i += end + 2
		if i >= len(body) {
			return nil, nil, false
		}
		switch body[i] {
		case ',':
			i++
		case ']':
			return row, body[i+1:], true
		default:
			return nil, nil, false
		}
	}
}
