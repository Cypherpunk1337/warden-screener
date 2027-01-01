package spot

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

const spotWeightLimit = 6000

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
				ratio := float64(used) / spotWeightLimit
				if ratio > 0.8 {
					pause := time.Duration((ratio-0.8)*5*60) * time.Second
					c.throttleUntil = time.Now().Add(pause)
					slog.Warn("approaching rate limit", "usedWeight", used, "limit", spotWeightLimit, "pause", pause)
				}
			}
		}

		return body, nil
	}
}

func (c *API) FetchExchangeInfo(ctx context.Context) (*ExchangeInfo, error) {
	raw, err := c.get(ctx, c.baseURL+"/api/v3/exchangeInfo", nil)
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
			Symbol:     s.Symbol,
			TickSize:   tick,
			Status:     s.Status,
			BaseAsset:  s.BaseAsset,
			QuoteAsset: s.QuoteAsset,
		})
	}

	return &ExchangeInfo{Symbols: symbols}, nil
}

func (c *API) FetchDepthSnapshot(ctx context.Context, symbol string, limit int) (*DepthSnapshot, error) {
	params := map[string]string{
		"symbol": symbol,
		"limit":  strconv.Itoa(limit),
	}

	raw, err := c.get(ctx, c.baseURL+"/api/v3/depth", params)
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

func (c *API) FetchTicker24h(ctx context.Context) ([]Ticker24h, error) {
	raw, err := c.get(ctx, c.baseURL+"/api/v3/ticker/24hr", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch ticker 24h: %w", err)
	}

	var resp []ticker24hResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("parse ticker 24h: %w", err)
	}

	tickers := make([]Ticker24h, 0, len(resp))
	for _, t := range resp {
		priceChange, err := strconv.ParseFloat(t.PriceChange, 64)
		if err != nil {
			slog.Warn("ticker24h: parse price change failed", "symbol", t.Symbol, "error", err)
			continue
		}
		pricePct, err := strconv.ParseFloat(t.PriceChangePercent, 64)
		if err != nil {
			slog.Warn("ticker24h: parse price change pct failed", "symbol", t.Symbol, "error", err)
			continue
		}
		lastPrice, err := strconv.ParseFloat(t.LastPrice, 64)
		if err != nil {
			slog.Warn("ticker24h: parse last price failed", "symbol", t.Symbol, "error", err)
			continue
		}
		quoteVol, err := strconv.ParseFloat(t.QuoteVolume, 64)
		if err != nil {
			slog.Warn("ticker24h: parse quote volume failed", "symbol", t.Symbol, "error", err)
			continue
		}

		tickers = append(tickers, Ticker24h{
			Symbol:             t.Symbol,
			PriceChange:        priceChange,
			PriceChangePercent: pricePct,
			LastPrice:          lastPrice,
			QuoteVolume:        quoteVol,
		})
	}

	return tickers, nil
}

type exchangeInfoResponse struct {
	Symbols []struct {
		Symbol     string                   `json:"symbol"`
		Status     string                   `json:"status"`
		BaseAsset  string                   `json:"baseAsset"`
		QuoteAsset string                   `json:"quoteAsset"`
		Filters    []map[string]interface{} `json:"filters"`
	} `json:"symbols"`
}

type depthResponse struct {
	LastUpdateID int64      `json:"lastUpdateId"`
	Bids         [][]string `json:"bids"`
	Asks         [][]string `json:"asks"`
}

type ticker24hResponse struct {
	Symbol             string `json:"symbol"`
	PriceChange        string `json:"priceChange"`
	PriceChangePercent string `json:"priceChangePercent"`
	LastPrice          string `json:"lastPrice"`
	QuoteVolume        string `json:"quoteVolume"`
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
