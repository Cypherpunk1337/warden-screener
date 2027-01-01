package spot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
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
	raw, err := a.get(ctx, a.baseURL+"/spot/currency_pairs", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch currency pairs: %w", err)
	}

	var pairs []currencyPair
	if err := json.Unmarshal(raw, &pairs); err != nil {
		return nil, fmt.Errorf("parse currency pairs: %w", err)
	}

	symbols := make([]SymbolInfo, 0, len(pairs))
	for _, p := range pairs {
		symbols = append(symbols, SymbolInfo{
			Symbol:   p.ID,
			Base:     p.Base,
			Quote:    p.Quote,
			TickSize: precisionToTickSize(p.Precision),
			Status:   p.TradeStatus,
		})
	}

	return &ExchangeInfo{Symbols: symbols}, nil
}

func (a *API) FetchDepthSnapshot(ctx context.Context, symbol string, limit int) ([]Level, []Level, error) {
	params := map[string]string{
		"currency_pair": symbol,
		"limit":         strconv.Itoa(limit),
	}

	raw, err := a.get(ctx, a.baseURL+"/spot/order_book", params)
	if err != nil {
		return nil, nil, fmt.Errorf("fetch depth: %w", err)
	}

	var resp depthData
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, nil, fmt.Errorf("parse depth: %w", err)
	}

	return parseLevels(resp.Asks), parseLevels(resp.Bids), nil
}

func (a *API) FetchTickers(ctx context.Context) (map[string]float64, error) {
	raw, err := a.get(ctx, a.baseURL+"/spot/tickers", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch tickers: %w", err)
	}

	var tickers []tickerInfo
	if err := json.Unmarshal(raw, &tickers); err != nil {
		return nil, fmt.Errorf("parse tickers: %w", err)
	}

	volumes := make(map[string]float64, len(tickers))
	for _, t := range tickers {
		vol, err := strconv.ParseFloat(t.QuoteVolume, 64)
		if err != nil {
			continue
		}
		if vol > 0 {
			volumes[t.CurrencyPair] = vol
		}
	}

	return volumes, nil
}

type currencyPair struct {
	ID          string `json:"id"`
	Base        string `json:"base"`
	Quote       string `json:"quote"`
	Precision   int32  `json:"precision"`
	TradeStatus string `json:"trade_status"`
}

type depthData struct {
	Asks [][]string `json:"asks"`
	Bids [][]string `json:"bids"`
}

type tickerInfo struct {
	CurrencyPair string `json:"currency_pair"`
	QuoteVolume  string `json:"quote_volume"`
}

func precisionToTickSize(precision int32) string {
	if precision < 0 {
		return "1"
	}
	return strconv.FormatFloat(math.Pow(10, float64(-precision)), 'f', int(precision), 64)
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
