package futures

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
	raw, err := a.get(ctx, a.baseURL+"/api/v1/contracts/active", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch contracts: %w", err)
	}

	data, err := kucoin.UnwrapResponse(raw)
	if err != nil {
		return nil, fmt.Errorf("contracts response: %w", err)
	}

	var contracts []contractData
	if err := json.Unmarshal(data, &contracts); err != nil {
		return nil, fmt.Errorf("parse contracts: %w", err)
	}

	symbols := make([]SymbolInfo, 0, len(contracts))
	for _, c := range contracts {
		if c.QuoteCurrency != "USDT" || c.IsInverse || c.ExpireDate != nil {
			continue
		}
		symbols = append(symbols, SymbolInfo{
			Symbol:     c.Symbol,
			Base:       c.BaseCurrency,
			TickSize:   strconv.FormatFloat(c.TickSize, 'f', -1, 64),
			Status:     c.Status,
			Multiplier: strconv.FormatFloat(c.Multiplier, 'f', -1, 64),
		})
	}

	return &ExchangeInfo{Symbols: symbols}, nil
}

func (a *API) FetchDepthSnapshot(ctx context.Context, symbol string) (*DepthSnapshot, error) {
	params := map[string]string{
		"symbol": symbol,
	}

	raw, err := a.get(ctx, a.baseURL+"/api/v1/level2/snapshot", params)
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

	return &DepthSnapshot{
		Sequence: resp.Sequence,
		Bids:     parseLevels(resp.Bids),
		Asks:     parseLevels(resp.Asks),
	}, nil
}

func (a *API) FetchTickers(ctx context.Context) (map[string]float64, error) {
	raw, err := a.get(ctx, a.baseURL+"/api/v1/contracts/active", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch contracts: %w", err)
	}

	data, err := kucoin.UnwrapResponse(raw)
	if err != nil {
		return nil, fmt.Errorf("contracts response: %w", err)
	}

	var contracts []contractData
	if err := json.Unmarshal(data, &contracts); err != nil {
		return nil, fmt.Errorf("parse contracts: %w", err)
	}

	volumes := make(map[string]float64, len(contracts))
	for _, c := range contracts {
		if c.TurnoverOf24h > 0 {
			volumes[c.Symbol] = c.TurnoverOf24h
		}
	}

	return volumes, nil
}

type contractData struct {
	Symbol        string  `json:"symbol"`
	BaseCurrency  string  `json:"baseCurrency"`
	QuoteCurrency string  `json:"quoteCurrency"`
	TickSize      float64 `json:"tickSize"`
	Multiplier    float64 `json:"multiplier"`
	Status        string  `json:"status"`
	TurnoverOf24h float64 `json:"turnoverOf24h"`
	ExpireDate    *int64  `json:"expireDate"`
	IsInverse     bool    `json:"isInverse"`
}

type depthData struct {
	Sequence int64               `json:"sequence"`
	Bids     [][]json.RawMessage `json:"bids"`
	Asks     [][]json.RawMessage `json:"asks"`
}

func parseLevels(raw [][]json.RawMessage) []Level {
	levels := make([]Level, 0, len(raw))
	for _, r := range raw {
		if len(r) < 2 {
			continue
		}
		var price float64
		if err := json.Unmarshal(r[0], &price); err != nil {
			continue
		}
		var qty float64
		if err := json.Unmarshal(r[1], &qty); err != nil {
			continue
		}
		levels = append(levels, Level{Price: price, Qty: qty})
	}
	return levels
}
