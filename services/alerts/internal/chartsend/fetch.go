package chartsend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	asterfutures "warden/exchange-clients/aster/futures"
	asterspot "warden/exchange-clients/aster/spot"
	binancefutures "warden/exchange-clients/binance/futures"
	bitgetfutures "warden/exchange-clients/bitget/futures"
	bitgetspot "warden/exchange-clients/bitget/spot"
	bybitlinear "warden/exchange-clients/bybit/linear"
	"warden/exchange-clients/config"
	gatefutures "warden/exchange-clients/gate/futures"
	gatespot "warden/exchange-clients/gate/spot"
	hlfutures "warden/exchange-clients/hyperliquid/futures"
	kucoinfutures "warden/exchange-clients/kucoin/futures"
	kucoinspot "warden/exchange-clients/kucoin/spot"

	"warden/services/alerts/internal/chartimg"
)

const (
	binanceQuoteVolumeColumn = 7
	binanceMinColumns        = 8
	bybitMinColumns          = 7
	okxMinColumns            = 8
	okxQuoteVolumeColumn     = 7
)

var (
	bybitIntervals = map[string]string{"1m": "1", "5m": "5", "15m": "15", "1h": "60", "4h": "240"}
	okxBars        = map[string]string{"1m": "1m", "5m": "5m", "15m": "15m", "1h": "1H", "4h": "4H"}
)

type Hosts struct {
	BinanceFutures string
	BinanceSpot    string
	Bybit          string
	Okx            string
	Gate           string
	AsterFutures   string
	AsterSpot      string
	Bitget         string
	KucoinSpot     string
	KucoinFutures  string
	Hyperliquid    string
}

type markets struct {
	limit          int
	client         *http.Client
	binanceSpotURL string
	bybitURL       string
	okxURL         string
	binanceFutures *binancefutures.API
	bybitLinear    *bybitlinear.API
	gateFutures    *gatefutures.API
	gateSpot       *gatespot.API
	asterFutures   *asterfutures.API
	asterSpot      *asterspot.API
	bitgetFutures  *bitgetfutures.API
	bitgetSpot     *bitgetspot.API
	kucoinFutures  *kucoinfutures.API
	kucoinSpot     *kucoinspot.API
	hyperliquid    *hlfutures.API
}

func newMarkets(cfg Config) *markets {
	client := &http.Client{Timeout: cfg.FetchTimeout}
	market := func(baseURL string) config.MarketConfig { return config.MarketConfig{BaseURL: baseURL} }
	return &markets{
		limit:          cfg.Limit,
		client:         client,
		binanceSpotURL: cfg.Hosts.BinanceSpot,
		bybitURL:       cfg.Hosts.Bybit,
		okxURL:         cfg.Hosts.Okx,
		binanceFutures: binancefutures.NewAPI(market(cfg.Hosts.BinanceFutures), client),
		bybitLinear:    bybitlinear.NewAPI(market(cfg.Hosts.Bybit), client),
		gateFutures:    gatefutures.NewAPI(market(cfg.Hosts.Gate), client),
		gateSpot:       gatespot.NewAPI(market(cfg.Hosts.Gate), client),
		asterFutures:   asterfutures.NewAPI(market(cfg.Hosts.AsterFutures), client),
		asterSpot:      asterspot.NewAPI(market(cfg.Hosts.AsterSpot), client),
		bitgetFutures:  bitgetfutures.NewAPI(market(cfg.Hosts.Bitget), client),
		bitgetSpot:     bitgetspot.NewAPI(market(cfg.Hosts.Bitget), client),
		kucoinFutures:  kucoinfutures.NewAPI(market(cfg.Hosts.KucoinFutures), client),
		kucoinSpot:     kucoinspot.NewAPI(market(cfg.Hosts.KucoinSpot), client),
		hyperliquid:    hlfutures.NewAPI(market(cfg.Hosts.Hyperliquid), client),
	}
}

func convert[K any](rows []K, err error, toCandle func(K) chartimg.Candle) ([]chartimg.Candle, error) {
	if err != nil {
		return nil, err
	}
	candles := make([]chartimg.Candle, len(rows))
	for i, row := range rows {
		candles[i] = toCandle(row)
	}
	return candles, nil
}

func (m *markets) fetch(ctx context.Context, exchange, market, symbol, interval string) ([]chartimg.Candle, error) {
	candles, err := m.fetchRaw(ctx, exchange, market, symbol, interval)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(candles, func(a, b chartimg.Candle) int {
		switch {
		case a.OpenTime < b.OpenTime:
			return -1
		case a.OpenTime > b.OpenTime:
			return 1
		}
		return 0
	})
	candles = slices.CompactFunc(candles, func(a, b chartimg.Candle) bool { return a.OpenTime == b.OpenTime })
	if len(candles) > m.limit {
		candles = candles[len(candles)-m.limit:]
	}
	return candles, nil
}

func (m *markets) fetchRaw(ctx context.Context, exchange, market, symbol, interval string) ([]chartimg.Candle, error) {
	limit := m.limit
	endMs := time.Now().UnixMilli()
	startMs := endMs - int64(limit)*intervalMillis[interval]

	switch exchange + ":" + market {
	case "binance:futures":
		rows, err := m.binanceFutures.FetchKlines(ctx, symbol, interval, limit, nil)
		return convert(rows, err, func(k binancefutures.Kline) chartimg.Candle {
			return chartimg.Candle{OpenTime: k.OpenTime, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, QuoteVolume: k.QuoteVolume}
		})
	case "binance:spot":
		return m.fetchBinanceSpot(ctx, symbol, interval)
	case "bybit:linear":
		rows, err := m.bybitLinear.FetchKlines(ctx, symbol, bybitIntervals[interval], limit, nil)
		return convert(rows, err, func(k bybitlinear.Kline) chartimg.Candle {
			return chartimg.Candle{OpenTime: k.OpenTime, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, QuoteVolume: k.QuoteVolume}
		})
	case "bybit:spot":
		return m.fetchBybitSpot(ctx, symbol, interval)
	case "okx:swap", "okx:spot":
		return m.fetchOkx(ctx, symbol, interval)
	case "gate:futures":
		rows, err := m.gateFutures.FetchKlines(ctx, symbol, interval, limit, nil)
		return convert(rows, err, func(k gatefutures.Kline) chartimg.Candle {
			return chartimg.Candle{OpenTime: k.OpenTime, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, QuoteVolume: k.QuoteVolume}
		})
	case "gate:spot":
		rows, err := m.gateSpot.FetchKlines(ctx, symbol, interval, limit, nil)
		return convert(rows, err, func(k gatespot.Kline) chartimg.Candle {
			return chartimg.Candle{OpenTime: k.OpenTime, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, QuoteVolume: k.QuoteVolume}
		})
	case "aster:futures":
		rows, err := m.asterFutures.FetchKlines(ctx, symbol, interval, limit, nil)
		return convert(rows, err, func(k asterfutures.Kline) chartimg.Candle {
			return chartimg.Candle{OpenTime: k.OpenTime, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, QuoteVolume: k.QuoteVolume}
		})
	case "aster:spot":
		rows, err := m.asterSpot.FetchKlines(ctx, symbol, interval, limit, nil)
		return convert(rows, err, func(k asterspot.Kline) chartimg.Candle {
			return chartimg.Candle{OpenTime: k.OpenTime, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, QuoteVolume: k.QuoteVolume}
		})
	case "bitget:futures":
		rows, err := m.bitgetFutures.FetchKlines(ctx, symbol, interval, limit, nil)
		return convert(rows, err, func(k bitgetfutures.Kline) chartimg.Candle {
			return chartimg.Candle{OpenTime: k.OpenTime, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, QuoteVolume: k.QuoteVolume}
		})
	case "bitget:spot":
		rows, err := m.bitgetSpot.FetchKlines(ctx, symbol, interval, limit, nil)
		return convert(rows, err, func(k bitgetspot.Kline) chartimg.Candle {
			return chartimg.Candle{OpenTime: k.OpenTime, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, QuoteVolume: k.QuoteVolume}
		})
	case "kucoin:futures":
		rows, err := m.kucoinFutures.FetchKlines(ctx, symbol, interval, startMs/1000, endMs/1000)
		return convert(rows, err, func(k kucoinfutures.Kline) chartimg.Candle {
			return chartimg.Candle{OpenTime: k.OpenTime, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, QuoteVolume: k.QuoteVolume}
		})
	case "kucoin:spot":
		rows, err := m.kucoinSpot.FetchKlines(ctx, symbol, interval, startMs/1000, endMs/1000)
		return convert(rows, err, func(k kucoinspot.Kline) chartimg.Candle {
			return chartimg.Candle{OpenTime: k.OpenTime, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, QuoteVolume: k.QuoteVolume}
		})
	case "hyperliquid:futures":
		rows, err := m.hyperliquid.FetchKlines(ctx, symbol, interval, startMs, endMs)
		return convert(rows, err, func(k hlfutures.Kline) chartimg.Candle {
			return chartimg.Candle{OpenTime: k.OpenTime, Open: k.Open, High: k.High, Low: k.Low, Close: k.Close, QuoteVolume: k.QuoteVolume}
		})
	}
	return nil, fmt.Errorf("unsupported market %s %s", exchange, market)
}

func (m *markets) get(ctx context.Context, endpoint string, query url.Values) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("new request: %w", err)
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return body, nil
}

func (m *markets) fetchBinanceSpot(ctx context.Context, symbol, interval string) ([]chartimg.Candle, error) {
	body, err := m.get(ctx, m.binanceSpotURL+"/api/v3/klines", url.Values{
		"symbol":   {symbol},
		"interval": {interval},
		"limit":    {strconv.Itoa(m.limit)},
	})
	if err != nil {
		return nil, fmt.Errorf("binance spot klines %s: %w", symbol, err)
	}
	var rows [][]json.RawMessage
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("parse binance spot klines %s: %w", symbol, err)
	}
	candles := make([]chartimg.Candle, 0, len(rows))
	for _, row := range rows {
		if len(row) < binanceMinColumns {
			continue
		}
		var openTime int64
		if err := json.Unmarshal(row[0], &openTime); err != nil {
			return nil, fmt.Errorf("parse binance spot open time: %w", err)
		}
		values := make([]string, 0, 5)
		for _, column := range []int{1, 2, 3, 4, binanceQuoteVolumeColumn} {
			var value string
			if err := json.Unmarshal(row[column], &value); err != nil {
				return nil, fmt.Errorf("parse binance spot column %d: %w", column, err)
			}
			values = append(values, value)
		}
		candle, err := candleFromStrings(openTime, values)
		if err != nil {
			return nil, fmt.Errorf("parse binance spot kline: %w", err)
		}
		candles = append(candles, candle)
	}
	return candles, nil
}

func (m *markets) fetchBybitSpot(ctx context.Context, symbol, interval string) ([]chartimg.Candle, error) {
	body, err := m.get(ctx, m.bybitURL+"/v5/market/kline", url.Values{
		"category": {"spot"},
		"symbol":   {symbol},
		"interval": {bybitIntervals[interval]},
		"limit":    {strconv.Itoa(m.limit)},
	})
	if err != nil {
		return nil, fmt.Errorf("bybit spot klines %s: %w", symbol, err)
	}
	var parsed struct {
		RetCode int    `json:"retCode"`
		RetMsg  string `json:"retMsg"`
		Result  struct {
			List [][]string `json:"list"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("parse bybit spot klines %s: %w", symbol, err)
	}
	if parsed.RetCode != 0 {
		return nil, fmt.Errorf("bybit spot klines %s: %d %s", symbol, parsed.RetCode, parsed.RetMsg)
	}
	candles := make([]chartimg.Candle, 0, len(parsed.Result.List))
	for _, row := range parsed.Result.List {
		if len(row) < bybitMinColumns {
			continue
		}
		openTime, err := strconv.ParseInt(row[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse bybit spot open time: %w", err)
		}
		candle, err := candleFromStrings(openTime, []string{row[1], row[2], row[3], row[4], row[6]})
		if err != nil {
			return nil, fmt.Errorf("parse bybit spot kline: %w", err)
		}
		candles = append(candles, candle)
	}
	return candles, nil
}

func (m *markets) fetchOkx(ctx context.Context, symbol, interval string) ([]chartimg.Candle, error) {
	body, err := m.get(ctx, m.okxURL+"/api/v5/market/candles", url.Values{
		"instId": {symbol},
		"bar":    {okxBars[interval]},
		"limit":  {strconv.Itoa(m.limit)},
	})
	if err != nil {
		return nil, fmt.Errorf("okx klines %s: %w", symbol, err)
	}
	var parsed struct {
		Code string     `json:"code"`
		Msg  string     `json:"msg"`
		Data [][]string `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("parse okx klines %s: %w", symbol, err)
	}
	if parsed.Code != "0" {
		return nil, fmt.Errorf("okx klines %s: %s %s", symbol, parsed.Code, parsed.Msg)
	}
	candles := make([]chartimg.Candle, 0, len(parsed.Data))
	for _, row := range parsed.Data {
		if len(row) < okxMinColumns {
			continue
		}
		openTime, err := strconv.ParseInt(row[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse okx open time: %w", err)
		}
		candle, err := candleFromStrings(openTime, []string{row[1], row[2], row[3], row[4], row[okxQuoteVolumeColumn]})
		if err != nil {
			return nil, fmt.Errorf("parse okx kline: %w", err)
		}
		candles = append(candles, candle)
	}
	return candles, nil
}

func candleFromStrings(openTime int64, values []string) (chartimg.Candle, error) {
	parsed := make([]float64, len(values))
	for i, value := range values {
		number, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return chartimg.Candle{}, err
		}
		parsed[i] = number
	}
	return chartimg.Candle{OpenTime: openTime, Open: parsed[0], High: parsed[1], Low: parsed[2], Close: parsed[3], QuoteVolume: parsed[4]}, nil
}
