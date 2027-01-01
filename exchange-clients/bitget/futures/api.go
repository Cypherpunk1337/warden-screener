package futures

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

		if remainStr := resp.Header.Get("X-Mbx-Used-Remain-Limit"); remainStr != "" {
			if remaining, err := strconv.Atoi(remainStr); err == nil && remaining <= 2 {
				a.throttleUntil = time.Now().Add(time.Second)
				slog.Warn("approaching rate limit", "remaining", remaining, "pause", time.Second)
			}
		}

		return body, nil
	}
}

func (a *API) FetchSymbols(ctx context.Context) (*ExchangeInfo, error) {
	params := map[string]string{
		"productType": "USDT-FUTURES",
	}

	raw, err := a.get(ctx, a.baseURL+"/api/v2/mix/market/contracts", params)
	if err != nil {
		return nil, fmt.Errorf("fetch contracts: %w", err)
	}

	var resp response[[]contractInfo]
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("parse contracts: %w", err)
	}

	if resp.Code != "00000" {
		return nil, fmt.Errorf("bitget api error: %s %s", resp.Code, resp.Msg)
	}

	symbols := make([]SymbolInfo, 0, len(resp.Data))
	for _, s := range resp.Data {
		symbols = append(symbols, SymbolInfo{
			Symbol:     s.Symbol,
			BaseCoin:   s.BaseCoin,
			QuoteCoin:  s.QuoteCoin,
			SymbolType: s.SymbolType,
			TickSize:   precisionToTickSize(s.PricePlace),
			Status:     s.SymbolStatus,
		})
	}

	return &ExchangeInfo{Symbols: symbols}, nil
}

func (a *API) FetchDepthSnapshot(ctx context.Context, symbol string, limit int) ([]Level, []Level, error) {
	params := map[string]string{
		"symbol":      symbol,
		"productType": "USDT-FUTURES",
		"limit":       strconv.Itoa(limit),
	}

	raw, err := a.get(ctx, a.baseURL+"/api/v2/mix/market/orderbook", params)
	if err != nil {
		return nil, nil, fmt.Errorf("fetch depth: %w", err)
	}

	var resp response[depthData]
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, nil, fmt.Errorf("parse depth: %w", err)
	}

	if resp.Code != "00000" {
		return nil, nil, fmt.Errorf("bitget api error: %s %s", resp.Code, resp.Msg)
	}

	return parseLevels(resp.Data.Asks), parseLevels(resp.Data.Bids), nil
}

func (a *API) FetchTickers(ctx context.Context) (map[string]float64, error) {
	params := map[string]string{
		"productType": "USDT-FUTURES",
	}

	raw, err := a.get(ctx, a.baseURL+"/api/v2/mix/market/tickers", params)
	if err != nil {
		return nil, fmt.Errorf("fetch tickers: %w", err)
	}

	var resp response[[]tickerInfo]
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("parse tickers: %w", err)
	}

	if resp.Code != "00000" {
		return nil, fmt.Errorf("bitget api error: %s %s", resp.Code, resp.Msg)
	}

	volumes := make(map[string]float64, len(resp.Data))
	for _, t := range resp.Data {
		vol, err := strconv.ParseFloat(t.QuoteVolume, 64)
		if err != nil {
			continue
		}
		if vol > 0 {
			volumes[t.Symbol] = vol
		}
	}

	return volumes, nil
}

type response[T any] struct {
	Code string `json:"code"`
	Msg  string `json:"msg"`
	Data T      `json:"data"`
}

type contractInfo struct {
	Symbol       string `json:"symbol"`
	BaseCoin     string `json:"baseCoin"`
	QuoteCoin    string `json:"quoteCoin"`
	SymbolType   string `json:"symbolType"`
	SymbolStatus string `json:"symbolStatus"`
	PricePlace   string `json:"pricePlace"`
}

type depthData struct {
	Asks [][]string `json:"asks"`
	Bids [][]string `json:"bids"`
	Ts   string     `json:"ts"`
}

type tickerInfo struct {
	Symbol      string `json:"symbol"`
	QuoteVolume string `json:"quoteVolume"`
}

func precisionToTickSize(precision string) string {
	p, err := strconv.Atoi(precision)
	if err != nil || p < 0 {
		return precision
	}
	return strconv.FormatFloat(math.Pow(10, float64(-p)), 'f', p, 64)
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
