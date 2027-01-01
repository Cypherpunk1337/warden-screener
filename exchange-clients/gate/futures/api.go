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

		if limitStr := resp.Header.Get("X-Gate-RateLimit-Limit"); limitStr != "" {
			if remainStr := resp.Header.Get("X-Gate-RateLimit-Requests-Remain"); remainStr != "" {
				limit, err1 := strconv.Atoi(limitStr)
				remaining, err2 := strconv.Atoi(remainStr)
				if err1 == nil && err2 == nil && limit > 0 {
					ratio := float64(remaining) / float64(limit)
					if ratio < 0.2 {
						if resetStr := resp.Header.Get("X-Gate-RateLimit-Reset-Timestamp"); resetStr != "" {
							if resetTs, err := strconv.ParseInt(resetStr, 10, 64); err == nil {
								a.throttleUntil = time.Unix(resetTs, 0)
								slog.Warn("approaching rate limit", "remaining", remaining, "limit", limit, "resetAt", a.throttleUntil)
							}
						}
					}
				}
			}
		}

		return body, nil
	}
}

func (a *API) FetchSymbols(ctx context.Context) (*ExchangeInfo, error) {
	raw, err := a.get(ctx, a.baseURL+"/futures/usdt/contracts", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch contracts: %w", err)
	}

	var contracts []contractInfo
	if err := json.Unmarshal(raw, &contracts); err != nil {
		return nil, fmt.Errorf("parse contracts: %w", err)
	}

	symbols := make([]SymbolInfo, 0, len(contracts))
	for _, c := range contracts {
		base := c.Name
		if parts := strings.SplitN(c.Name, "_", 2); len(parts) > 0 {
			base = parts[0]
		}

		symbols = append(symbols, SymbolInfo{
			Symbol:           c.Name,
			Base:             base,
			TickSize:         c.OrderPriceRound,
			Status:           c.Status,
			InDelisting:      c.InDelisting,
			QuantoMultiplier: c.QuantoMultiplier,
		})
	}

	return &ExchangeInfo{Symbols: symbols}, nil
}

func (a *API) FetchDepthSnapshot(ctx context.Context, contract string, limit int) ([]Level, []Level, error) {
	params := map[string]string{
		"contract": contract,
		"limit":    strconv.Itoa(limit),
	}

	raw, err := a.get(ctx, a.baseURL+"/futures/usdt/order_book", params)
	if err != nil {
		return nil, nil, fmt.Errorf("fetch depth: %w", err)
	}

	var resp depthData
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, nil, fmt.Errorf("parse depth: %w", err)
	}

	return parseOrderBookItems(resp.Asks), parseOrderBookItems(resp.Bids), nil
}

func (a *API) FetchTickers(ctx context.Context) (map[string]float64, error) {
	raw, err := a.get(ctx, a.baseURL+"/futures/usdt/tickers", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch tickers: %w", err)
	}

	var tickers []tickerInfo
	if err := json.Unmarshal(raw, &tickers); err != nil {
		return nil, fmt.Errorf("parse tickers: %w", err)
	}

	volumes := make(map[string]float64, len(tickers))
	for _, t := range tickers {
		vol, err := strconv.ParseFloat(t.Volume24hQuote, 64)
		if err != nil {
			continue
		}
		if vol > 0 {
			volumes[t.Contract] = vol
		}
	}

	return volumes, nil
}

type contractInfo struct {
	Name             string `json:"name"`
	OrderPriceRound  string `json:"order_price_round"`
	Status           string `json:"status"`
	InDelisting      bool   `json:"in_delisting"`
	QuantoMultiplier string `json:"quanto_multiplier"`
}

type depthData struct {
	Asks []orderBookItem `json:"asks"`
	Bids []orderBookItem `json:"bids"`
}

type orderBookItem struct {
	P string `json:"p"`
	S int64  `json:"s"`
}

type tickerInfo struct {
	Contract       string `json:"contract"`
	Volume24hQuote string `json:"volume_24h_quote"`
}

func parseOrderBookItems(items []orderBookItem) []Level {
	levels := make([]Level, 0, len(items))
	for _, item := range items {
		price, err := strconv.ParseFloat(item.P, 64)
		if err != nil {
			continue
		}
		levels = append(levels, Level{Price: price, Qty: float64(item.S)})
	}
	return levels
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
