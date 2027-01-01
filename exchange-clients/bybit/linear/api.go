package linear

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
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

func (a *API) get(ctx context.Context, url string, params map[string]string) ([]byte, error) {
	backoff := time.Second
	for attempt := 0; ; attempt++ {
		if wait := time.Until(a.throttleUntil); wait > 0 {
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

		resp, err := a.httpClient.Do(req)
		if err != nil {
			return nil, err
		}

		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}

		if resp.StatusCode == 403 {
			slog.Warn("rate limited (403), retrying", "attempt", attempt, "backoff", backoff)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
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

		var peek struct {
			RetCode int `json:"retCode"`
		}
		if json.Unmarshal(body, &peek) == nil && peek.RetCode == 10006 {
			waitDuration := backoff
			if resetTs := resp.Header.Get("X-Bapi-Limit-Reset-Timestamp"); resetTs != "" {
				if ts, err := strconv.ParseInt(resetTs, 10, 64); err == nil {
					waitDuration = time.Until(time.UnixMilli(ts))
					if waitDuration < time.Second {
						waitDuration = time.Second
					}
				}
			}
			slog.Warn("rate limited (retCode 10006), retrying", "attempt", attempt, "wait", waitDuration)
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

		if limitStr := resp.Header.Get("X-Bapi-Limit"); limitStr != "" {
			if remainStr := resp.Header.Get("X-Bapi-Limit-Status"); remainStr != "" {
				limit, err1 := strconv.Atoi(limitStr)
				remaining, err2 := strconv.Atoi(remainStr)
				if err1 == nil && err2 == nil && limit > 0 {
					ratio := float64(remaining) / float64(limit)
					if ratio < 0.2 {
						pause := time.Duration((0.2-ratio)*25) * time.Second
						a.throttleUntil = time.Now().Add(pause)
						slog.Warn("approaching rate limit", "remaining", remaining, "limit", limit, "pause", pause)
					}
				}
			}
		}

		return body, nil
	}
}

func (a *API) FetchInstruments(ctx context.Context) (*ExchangeInfo, error) {
	var allSymbols []SymbolInfo
	cursor := ""

	for {
		params := map[string]string{
			"category": "linear",
			"limit":    "1000",
		}
		if cursor != "" {
			params["cursor"] = cursor
		}

		raw, err := a.get(ctx, a.baseURL+"/v5/market/instruments-info", params)
		if err != nil {
			return nil, fmt.Errorf("fetch instruments: %w", err)
		}

		var resp response
		if err := json.Unmarshal(raw, &resp); err != nil {
			return nil, fmt.Errorf("parse instruments: %w", err)
		}

		if resp.RetCode != 0 {
			return nil, fmt.Errorf("bybit api error: %d %s", resp.RetCode, resp.RetMsg)
		}

		for _, s := range resp.Result.List {
			allSymbols = append(allSymbols, SymbolInfo{
				Symbol:       s.Symbol,
				BaseCoin:     s.BaseCoin,
				QuoteCoin:    s.QuoteCoin,
				TickSize:     s.PriceFilter.TickSize,
				Status:       s.Status,
				ContractType: s.ContractType,
			})
		}

		if resp.Result.NextPageCursor == "" {
			break
		}
		cursor = resp.Result.NextPageCursor
	}

	return &ExchangeInfo{Symbols: allSymbols}, nil
}

type response struct {
	RetCode int    `json:"retCode"`
	RetMsg  string `json:"retMsg"`
	Result  result `json:"result"`
}

type result struct {
	Category       string           `json:"category"`
	List           []instrumentInfo `json:"list"`
	NextPageCursor string           `json:"nextPageCursor"`
}

type instrumentInfo struct {
	Symbol       string      `json:"symbol"`
	BaseCoin     string      `json:"baseCoin"`
	QuoteCoin    string      `json:"quoteCoin"`
	Status       string      `json:"status"`
	ContractType string      `json:"contractType"`
	PriceFilter  priceFilter `json:"priceFilter"`
}

type priceFilter struct {
	TickSize string `json:"tickSize"`
}

func (a *API) FetchTickers(ctx context.Context) (map[string]float64, error) {
	params := map[string]string{
		"category": "linear",
	}

	raw, err := a.get(ctx, a.baseURL+"/v5/market/tickers", params)
	if err != nil {
		return nil, fmt.Errorf("fetch tickers: %w", err)
	}

	var resp tickerResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("parse tickers: %w", err)
	}

	if resp.RetCode != 0 {
		return nil, fmt.Errorf("bybit api error: %d %s", resp.RetCode, resp.RetMsg)
	}

	volumes := make(map[string]float64, len(resp.Result.List))
	for _, t := range resp.Result.List {
		vol, err := strconv.ParseFloat(t.Turnover24h, 64)
		if err != nil {
			continue
		}
		if vol > 0 {
			volumes[t.Symbol] = vol
		}
	}

	return volumes, nil
}

func (a *API) FetchKlines(ctx context.Context, symbol, interval string, limit int, end *int64) ([]Kline, error) {
	params := map[string]string{
		"category": "linear",
		"symbol":   symbol,
		"interval": interval,
		"limit":    strconv.Itoa(limit),
	}
	if end != nil {
		params["end"] = strconv.FormatInt(*end, 10)
	}

	raw, err := a.get(ctx, a.baseURL+"/v5/market/kline", params)
	if err != nil {
		return nil, fmt.Errorf("fetch klines %s: %w", symbol, err)
	}

	var resp klineResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("parse klines %s: %w", symbol, err)
	}

	if resp.RetCode != 0 {
		return nil, fmt.Errorf("bybit api error: %d %s", resp.RetCode, resp.RetMsg)
	}

	klines := make([]Kline, 0, len(resp.Result.List))
	for _, row := range resp.Result.List {
		if len(row) < 7 {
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

func parseKlineRow(row []string) (Kline, error) {
	startTime, err := strconv.ParseInt(row[0], 10, 64)
	if err != nil {
		return Kline{}, err
	}

	parseFloat := func(s string) (float64, error) {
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
	quoteVol, err := parseFloat(row[6])
	if err != nil {
		return Kline{}, err
	}

	return Kline{
		OpenTime:    startTime,
		Open:        open,
		High:        high,
		Low:         low,
		Close:       cl,
		Volume:      vol,
		QuoteVolume: quoteVol,
	}, nil
}

type klineResponse struct {
	RetCode int          `json:"retCode"`
	RetMsg  string       `json:"retMsg"`
	Result  klineResult  `json:"result"`
}

type klineResult struct {
	Symbol   string     `json:"symbol"`
	Category string     `json:"category"`
	List     [][]string `json:"list"`
}

type tickerResponse struct {
	RetCode int          `json:"retCode"`
	RetMsg  string       `json:"retMsg"`
	Result  tickerResult `json:"result"`
}

type tickerResult struct {
	List []tickerInfo `json:"list"`
}

type tickerInfo struct {
	Symbol      string `json:"symbol"`
	Turnover24h string `json:"turnover24h"`
}
