package kucoin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

var (
	ErrSymbolRequired  = errors.New("symbol required")
	ErrInvalidInterval = errors.New("interval invalid")
	ErrInvalidMarket   = errors.New("market_type invalid")
	ErrInvalidRange    = errors.New("range invalid")
	ErrUpstreamStatus  = errors.New("upstream status")
)

const maxResponseBytes = 8 << 20

const (
	maxRowsSpot    = 1500
	maxRowsFutures = 200
)

type interval struct {
	name        string
	granularity string
	seconds     int64
}

var intervals = map[string]interval{
	"1m":  {name: "1min", granularity: "1", seconds: 60},
	"5m":  {name: "5min", granularity: "5", seconds: 300},
	"15m": {name: "15min", granularity: "15", seconds: 900},
	"30m": {name: "30min", granularity: "30", seconds: 1800},
	"1h":  {name: "1hour", granularity: "60", seconds: 3600},
	"2h":  {name: "2hour", granularity: "120", seconds: 7200},
	"4h":  {name: "4hour", granularity: "240", seconds: 14400},
	"8h":  {name: "8hour", granularity: "480", seconds: 28800},
	"12h": {name: "12hour", granularity: "720", seconds: 43200},
	"1d":  {name: "1day", granularity: "1440", seconds: 86400},
}

type Service struct {
	client         *http.Client
	spotBaseURL    string
	futuresBaseURL string
}

type KlinesParams struct {
	MarketType string
	Symbol     string
	Interval   string
	FromSec    int64
	ToSec      int64
}

func NewService(spotBaseURL, futuresBaseURL string, timeout time.Duration) *Service {
	return &Service{
		client:         &http.Client{Timeout: timeout},
		spotBaseURL:    spotBaseURL,
		futuresBaseURL: futuresBaseURL,
	}
}

func (s *Service) FetchKlines(ctx context.Context, p KlinesParams) ([]byte, error) {
	if p.Symbol == "" {
		return nil, ErrSymbolRequired
	}
	iv, ok := intervals[p.Interval]
	if !ok {
		return nil, ErrInvalidInterval
	}
	if p.FromSec < 0 || p.ToSec <= 0 || p.ToSec <= p.FromSec {
		return nil, ErrInvalidRange
	}
	spot := p.MarketType == "spot"
	if !spot && p.MarketType != "futures" {
		return nil, ErrInvalidMarket
	}

	window := maxRowsFutures * iv.seconds
	if spot {
		window = maxRowsSpot * iv.seconds
	}

	var rows []json.RawMessage
	for to := p.ToSec; to > p.FromSec; {
		from := to - window
		if from < p.FromSec {
			from = p.FromSec
		}
		page, err := s.fetchPage(ctx, spot, p.Symbol, iv, from, to)
		if err != nil {
			return nil, err
		}
		rows = append(rows, page...)
		to = from - 1
	}

	return encodeRows(spot, rows)
}

func (s *Service) FetchServerTime(ctx context.Context, marketType string) ([]byte, error) {
	var endpoint string
	switch marketType {
	case "spot":
		endpoint = s.spotBaseURL + "/api/v1/timestamp"
	case "futures":
		endpoint = s.futuresBaseURL + "/api/v1/timestamp"
	default:
		return nil, ErrInvalidMarket
	}
	return s.get(ctx, endpoint)
}

func (s *Service) fetchPage(ctx context.Context, spot bool, symbol string, iv interval, fromSec, toSec int64) ([]json.RawMessage, error) {
	var endpoint string
	if spot {
		query := url.Values{
			"symbol":    {symbol},
			"tradeType": {"SPOT"},
			"interval":  {iv.name},
			"startAt":   {strconv.FormatInt(fromSec, 10)},
			"endAt":     {strconv.FormatInt(toSec, 10)},
		}
		endpoint = s.spotBaseURL + "/api/ua/v2/market/kline?" + query.Encode()
	} else {
		query := url.Values{
			"symbol":      {symbol},
			"granularity": {iv.granularity},
			"from":        {strconv.FormatInt(fromSec*1000, 10)},
			"to":          {strconv.FormatInt(toSec*1000, 10)},
		}
		endpoint = s.futuresBaseURL + "/api/v1/kline/query?" + query.Encode()
	}

	body, err := s.get(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return decodeRows(spot, body)
}

func (s *Service) get(ctx context.Context, endpoint string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %d", ErrUpstreamStatus, resp.StatusCode)
	}
	return body, nil
}

func decodeRows(spot bool, body []byte) ([]json.RawMessage, error) {
	if spot {
		var resp struct {
			Data struct {
				List []json.RawMessage `json:"list"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, err
		}
		return resp.Data.List, nil
	}
	var resp struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

func encodeRows(spot bool, rows []json.RawMessage) ([]byte, error) {
	if rows == nil {
		rows = []json.RawMessage{}
	}
	if spot {
		return json.Marshal(struct {
			Code string `json:"code"`
			Data struct {
				List []json.RawMessage `json:"list"`
			} `json:"data"`
		}{
			Code: "200000",
			Data: struct {
				List []json.RawMessage `json:"list"`
			}{List: rows},
		})
	}
	return json.Marshal(struct {
		Code string            `json:"code"`
		Data []json.RawMessage `json:"data"`
	}{Code: "200000", Data: rows})
}
