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
	"warden/exchange-clients/kucoin"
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

		if resp.StatusCode == 429 {
			slog.Warn("rate limited, retrying", "status", 429, "attempt", attempt, "backoff", backoff)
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

		if limitStr := resp.Header.Get("Gw-Ratelimit-Limit"); limitStr != "" {
			if remainStr := resp.Header.Get("Gw-Ratelimit-Remaining"); remainStr != "" {
				limit, err1 := strconv.Atoi(limitStr)
				remaining, err2 := strconv.Atoi(remainStr)
				if err1 == nil && err2 == nil && limit > 0 {
					ratio := float64(remaining) / float64(limit)
					if ratio < 0.2 {
						if resetStr := resp.Header.Get("Gw-Ratelimit-Reset"); resetStr != "" {
							if resetMs, err := strconv.ParseInt(resetStr, 10, 64); err == nil {
								a.throttleUntil = time.Now().Add(time.Duration(resetMs) * time.Millisecond)
								slog.Warn("approaching rate limit", "remaining", remaining, "limit", limit, "pause", time.Duration(resetMs)*time.Millisecond)
							}
						}
					}
				}
			}
		}

		return body, nil
	}
}

func (a *API) GetPublicToken(ctx context.Context) (*kucoin.PublicToken, error) {
	return kucoin.GetPublicToken(ctx, a.httpClient, a.baseURL)
}

func (a *API) BaseURL() string {
	return a.baseURL
}

func (a *API) HTTPClient() *http.Client {
	return a.httpClient
}

func (a *API) FetchSymbols(ctx context.Context) (*ExchangeInfo, error) {
	raw, err := a.get(ctx, a.baseURL+"/api/v2/symbols", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch symbols: %w", err)
	}

	data, err := kucoin.UnwrapResponse(raw)
	if err != nil {
		return nil, fmt.Errorf("symbols response: %w", err)
	}

	var pairs []symbolData
	if err := json.Unmarshal(data, &pairs); err != nil {
		return nil, fmt.Errorf("parse symbols: %w", err)
	}

	symbols := make([]SymbolInfo, 0, len(pairs))
	for _, p := range pairs {
		symbols = append(symbols, SymbolInfo{
			Symbol:   p.Symbol,
			Base:     p.BaseCurrency,
			Quote:    p.QuoteCurrency,
			TickSize: p.PriceIncrement,
			Trading:  p.EnableTrading,
		})
	}

	return &ExchangeInfo{Symbols: symbols}, nil
}

func (a *API) FetchDepthSnapshot(ctx context.Context, symbol string) (*DepthSnapshot, error) {
	params := map[string]string{
		"symbol": symbol,
	}

	raw, err := a.get(ctx, a.baseURL+"/api/v1/market/orderbook/level2_100", params)
	if err != nil {
		return nil, fmt.Errorf("fetch depth: %w", err)
	}

	data, err := kucoin.UnwrapResponse(raw)
	if err != nil {
		return nil, fmt.Errorf("depth response: %w", err)
	}

	var resp depthData
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("parse depth: %w", err)
	}

	seq, _ := strconv.ParseInt(resp.Sequence, 10, 64)

	return &DepthSnapshot{
		Sequence: seq,
		Bids:     parseLevels(resp.Bids),
		Asks:     parseLevels(resp.Asks),
	}, nil
}

func (a *API) FetchTickers(ctx context.Context) (map[string]float64, error) {
	raw, err := a.get(ctx, a.baseURL+"/api/v1/market/allTickers", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch tickers: %w", err)
	}

	data, err := kucoin.UnwrapResponse(raw)
	if err != nil {
		return nil, fmt.Errorf("tickers response: %w", err)
	}

	var result struct {
		Ticker []tickerData `json:"ticker"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("parse tickers: %w", err)
	}

	volumes := make(map[string]float64, len(result.Ticker))
	for _, t := range result.Ticker {
		vol, err := strconv.ParseFloat(t.VolValue, 64)
		if err != nil {
			continue
		}
		if vol > 0 {
			volumes[t.Symbol] = vol
		}
	}

	return volumes, nil
}

type symbolData struct {
	Symbol         string `json:"symbol"`
	BaseCurrency   string `json:"baseCurrency"`
	QuoteCurrency  string `json:"quoteCurrency"`
	PriceIncrement string `json:"priceIncrement"`
	EnableTrading  bool   `json:"enableTrading"`
}

type depthData struct {
	Sequence string     `json:"sequence"`
	Bids     [][]string `json:"bids"`
	Asks     [][]string `json:"asks"`
}

type tickerData struct {
	Symbol   string `json:"symbol"`
	VolValue string `json:"volValue"`
}

func parseLevels(raw [][]string) []Level {
	levels := make([]Level, 0, len(raw))
	for _, r := range raw {
		if len(r) < 2 {
			continue
		}
		price, err := strconv.ParseFloat(r[0], 64)
		if err != nil {
			continue
		}
		qty, err := strconv.ParseFloat(r[1], 64)
		if err != nil {
			continue
		}
		levels = append(levels, Level{Price: price, Qty: qty})
	}
	return levels
}
