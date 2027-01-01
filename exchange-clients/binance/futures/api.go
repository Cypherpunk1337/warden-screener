package futures

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"warden/exchange-clients/config"
)

type API struct {
	baseURL       string
	httpClient    *http.Client
	throttleUntil time.Time
}

func NewAPI(cfg config.MarketConfig, httpClient *http.Client) *API {
	return &API{
		baseURL:    cfg.BaseURL,
		httpClient: httpClient,
	}
}

const futuresWeightLimit = 2400

func (c *API) get(ctx context.Context, url string, params map[string]string) ([]byte, error) {
	backoff := time.Second
	for attempt := 0; ; attempt++ {
		if wait := time.Until(c.throttleUntil); wait > 0 {
			slog.Info("proactive throttle", "wait", wait)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		if len(params) > 0 {
			q := req.URL.Query()
			for k, v := range params {
				q.Set(k, v)
			}
			req.URL.RawQuery = q.Encode()
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}

		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}

		if resp.StatusCode == 429 || resp.StatusCode == 418 {
			waitDuration := backoff
			if bannedUntil := parseBannedUntil(string(body)); bannedUntil > 0 {
				waitDuration = time.Until(time.UnixMilli(bannedUntil))
				if waitDuration < time.Second {
					waitDuration = time.Second
				}
			}
			slog.Warn("rate limited, retrying", "status", resp.StatusCode, "attempt", attempt, "wait", waitDuration)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(waitDuration):
			}
			backoff *= 2
			if backoff > 60*time.Second {
				backoff = 60 * time.Second
			}
			continue
		}

		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
		}

		if usedStr := resp.Header.Get("X-MBX-USED-WEIGHT-1m"); usedStr != "" {
			if used, err := strconv.Atoi(usedStr); err == nil {
				ratio := float64(used) / futuresWeightLimit
				if ratio > 0.8 {
					pause := time.Duration((ratio-0.8)*5*60) * time.Second
					c.throttleUntil = time.Now().Add(pause)
					slog.Warn("approaching rate limit", "usedWeight", used, "limit", futuresWeightLimit, "pause", pause)
				}
			}
		}

		return body, nil
	}
}

func (c *API) FetchExchangeInfo(ctx context.Context) (*ExchangeInfo, error) {
	raw, err := c.get(ctx, c.baseURL+"/fapi/v1/exchangeInfo", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch exchange info: %w", err)
	}

	var resp exchangeInfoResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("parse exchange info: %w", err)
	}

	symbols := make([]SymbolInfo, 0, len(resp.Symbols))
	for _, s := range resp.Symbols {
		tick := tickSizeFromFilters(s.Filters)
		symbols = append(symbols, SymbolInfo{
			Symbol:       s.Symbol,
			TickSize:     tick,
			Status:       s.Status,
			ContractType: s.ContractType,
			BaseAsset:    s.BaseAsset,
			QuoteAsset:   s.QuoteAsset,
		})
	}

	return &ExchangeInfo{Symbols: symbols}, nil
}

func (c *API) FetchDepthSnapshot(ctx context.Context, symbol string, limit int) (*DepthSnapshot, error) {
	params := map[string]string{
		"symbol": symbol,
		"limit":  strconv.Itoa(limit),
	}

	raw, err := c.get(ctx, c.baseURL+"/fapi/v1/depth", params)
	if err != nil {
		return nil, fmt.Errorf("fetch depth %s: %w", symbol, err)
	}

	var resp depthResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("parse depth %s: %w", symbol, err)
	}

	return &DepthSnapshot{
		LastUpdateID: resp.LastUpdateID,
		Bids:         parseLevels(resp.Bids),
		Asks:         parseLevels(resp.Asks),
	}, nil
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

	var resp [][]json.RawMessage
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("parse klines %s: %w", symbol, err)
	}

	klines := make([]Kline, 0, len(resp))
	for _, row := range resp {
		if len(row) < 8 {
			continue
		}
		k, err := parseKlineRow(row)
		if err != nil {
			continue
		}
		klines = append(klines, k)
	}

	return klines, nil
}

func (c *API) FetchTicker24h(ctx context.Context) ([]Ticker24h, error) {
	raw, err := c.get(ctx, c.baseURL+"/fapi/v1/ticker/24hr", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch ticker 24h: %w", err)
	}

	var resp []ticker24hResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("parse ticker 24h: %w", err)
	}

	tickers := make([]Ticker24h, 0, len(resp))
	for _, t := range resp {
		priceChange, _ := strconv.ParseFloat(t.PriceChange, 64)
		pricePct, _ := strconv.ParseFloat(t.PriceChangePercent, 64)
		lastPrice, _ := strconv.ParseFloat(t.LastPrice, 64)
		quoteVol, _ := strconv.ParseFloat(t.QuoteVolume, 64)

		if quoteVol == 0 {
			vol, _ := strconv.ParseFloat(t.Volume, 64)
			quoteVol = vol * lastPrice
		}
		if quoteVol > 0 {
			tickers = append(tickers, Ticker24h{
				Symbol:             t.Symbol,
				PriceChange:        priceChange,
				PriceChangePercent: pricePct,
				LastPrice:          lastPrice,
				QuoteVolume:        quoteVol,
			})
		}
	}

	return tickers, nil
}

type ticker24hResponse struct {
	Symbol             string `json:"symbol"`
	PriceChange        string `json:"priceChange"`
	PriceChangePercent string `json:"priceChangePercent"`
	LastPrice          string `json:"lastPrice"`
	QuoteVolume        string `json:"quoteVolume"`
	Volume             string `json:"volume"`
}

type exchangeInfoResponse struct {
	Symbols []struct {
		Symbol       string                   `json:"symbol"`
		Status       string                   `json:"status"`
		ContractType string                   `json:"contractType"`
		BaseAsset    string                   `json:"baseAsset"`
		QuoteAsset   string                   `json:"quoteAsset"`
		Filters      []map[string]interface{} `json:"filters"`
	} `json:"symbols"`
}

type depthResponse struct {
	LastUpdateID int64      `json:"lastUpdateId"`
	Bids         [][]string `json:"bids"`
	Asks         [][]string `json:"asks"`
}

func parseLevels(raw [][]string) []Level {
	levels := make([]Level, 0, len(raw))
	for _, r := range raw {
		if len(r) < 2 {
			continue
		}
		price, err := strconv.ParseFloat(r[0], 64)
		if err != nil {
			slog.Warn("parseLevels: invalid price", "raw", r[0], "error", err)
			continue
		}
		qty, err := strconv.ParseFloat(r[1], 64)
		if err != nil {
			slog.Warn("parseLevels: invalid qty", "raw", r[1], "error", err)
			continue
		}
		levels = append(levels, Level{Price: price, Qty: qty})
	}
	return levels
}

func tickSizeFromFilters(filters []map[string]interface{}) string {
	for _, f := range filters {
		if f["filterType"] == "PRICE_FILTER" {
			if ts, ok := f["tickSize"].(string); ok {
				return ts
			}
		}
	}
	return ""
}

func parseKlineRow(row []json.RawMessage) (Kline, error) {
	var openTime, closeTime int64
	if err := json.Unmarshal(row[0], &openTime); err != nil {
		return Kline{}, err
	}
	if err := json.Unmarshal(row[6], &closeTime); err != nil {
		return Kline{}, err
	}

	parseFloat := func(raw json.RawMessage) (float64, error) {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return 0, err
		}
		return strconv.ParseFloat(s, 64)
	}

	open, err := parseFloat(row[1])
	if err != nil {
		return Kline{}, err
	}
	high, err := parseFloat(row[2])
	if err != nil {
		return Kline{}, err
	}
	low, err := parseFloat(row[3])
	if err != nil {
		return Kline{}, err
	}
	cl, err := parseFloat(row[4])
	if err != nil {
		return Kline{}, err
	}
	vol, err := parseFloat(row[5])
	if err != nil {
		return Kline{}, err
	}
	quoteVol, err := parseFloat(row[7])
	if err != nil {
		return Kline{}, err
	}

	var tradeCount int64
	if len(row) > 8 {
		_ = json.Unmarshal(row[8], &tradeCount)
	}
	var takerBuyQuote float64
	if len(row) > 10 {
		takerBuyQuote, _ = parseFloat(row[10])
	}

	return Kline{
		OpenTime:            openTime,
		Open:                open,
		High:                high,
		Low:                 low,
		Close:               cl,
		Volume:              vol,
		QuoteVolume:         quoteVol,
		CloseTime:           closeTime,
		TradeCount:          tradeCount,
		TakerBuyQuoteVolume: takerBuyQuote,
	}, nil
}

func parseBannedUntil(body string) int64 {
	idx := strings.Index(body, "banned until ")
	if idx < 0 {
		return 0
	}
	s := body[idx+len("banned until "):]
	end := strings.IndexAny(s, ".\"} ")
	if end > 0 {
		s = s[:end]
	}
	ts, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return ts
}
