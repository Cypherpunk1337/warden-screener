package spot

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
	params := map[string]string{
		"category": "spot",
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

	symbols := make([]SymbolInfo, 0, len(resp.Result.List))
	for _, s := range resp.Result.List {
		symbols = append(symbols, SymbolInfo{
			Symbol:    s.Symbol,
			BaseCoin:  s.BaseCoin,
			QuoteCoin: s.QuoteCoin,
			TickSize:  s.PriceFilter.TickSize,
			Status:    s.Status,
		})
	}

	return &ExchangeInfo{Symbols: symbols}, nil
}

type response struct {
	RetCode int    `json:"retCode"`
	RetMsg  string `json:"retMsg"`
	Result  result `json:"result"`
}

type result struct {
	Category string           `json:"category"`
	List     []instrumentInfo `json:"list"`
}

type instrumentInfo struct {
	Symbol      string      `json:"symbol"`
	BaseCoin    string      `json:"baseCoin"`
	QuoteCoin   string      `json:"quoteCoin"`
	Status      string      `json:"status"`
	PriceFilter priceFilter `json:"priceFilter"`
}

type priceFilter struct {
	TickSize string `json:"tickSize"`
}

func (a *API) FetchTickers(ctx context.Context) (map[string]float64, error) {
	params := map[string]string{
		"category": "spot",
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
