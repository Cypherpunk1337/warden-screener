package swap

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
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

func (a *API) FetchInstruments(ctx context.Context) (*ExchangeInfo, error) {
	body, err := a.get(ctx, a.baseURL+"/api/v5/public/instruments?instType=SWAP")
	if err != nil {
		return nil, fmt.Errorf("fetch instruments: %w", err)
	}

	var resp response
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse instruments: %w", err)
	}

	if resp.Code != "0" {
		return nil, fmt.Errorf("okx api error: %s %s", resp.Code, resp.Msg)
	}

	symbols := make([]SymbolInfo, 0, len(resp.Data))
	for _, s := range resp.Data {
		symbols = append(symbols, SymbolInfo{
			InstID:     s.InstID,
			InstFamily: s.InstFamily,
			SettleCcy:  s.SettleCcy,
			CtType:     s.CtType,
			State:      s.State,
			TickSz:     s.TickSz,
			CtVal:      s.CtVal,
		})
	}
	return &ExchangeInfo{Symbols: symbols}, nil
}

func (a *API) FetchKlines(ctx context.Context, instId, bar string, limit int, after *int64) ([]Kline, error) {
	intervalMs := intervalToMs(bar)
	if intervalMs == 0 {
		return nil, fmt.Errorf("unsupported interval: %s", bar)
	}

	url := fmt.Sprintf("%s/api/v5/market/history-candles?instId=%s&bar=%s&limit=%d", a.baseURL, instId, bar, limit)
	if after != nil {
		url += fmt.Sprintf("&after=%d", *after)
	}

	body, err := a.get(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("fetch klines %s: %w", instId, err)
	}

	var resp klineResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse klines %s: %w", instId, err)
	}

	if resp.Code != "0" {
		return nil, fmt.Errorf("okx api error: %s %s", resp.Code, resp.Msg)
	}

	klines := make([]Kline, 0, len(resp.Data))
	for _, row := range resp.Data {
		k, err := parseKlineRow(row, intervalMs)
		if err != nil {
			continue
		}
		klines = append(klines, k)
	}
	return klines, nil
}

type klineResponse struct {
	Code string     `json:"code"`
	Msg  string     `json:"msg"`
	Data [][]string `json:"data"`
}

func (a *API) get(ctx context.Context, url string) ([]byte, error) {
	backoff := time.Second
	for attempt := 0; ; attempt++ {
		if wait := time.Until(a.throttleUntil); wait > 0 {
			slog.Info("okx swap proactive throttle", "wait", wait)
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
		resp, err := a.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			slog.Warn("okx swap rate-limited or server error, retrying",
				"attempt", attempt, "status", resp.StatusCode, "backoff", backoff)
			a.throttleUntil = time.Now().Add(backoff)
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
			Code string `json:"code"`
		}
		if json.Unmarshal(body, &peek) == nil && peek.Code == "50011" {
			a.throttleUntil = time.Now().Add(backoff)
			slog.Warn("okx swap rate-limited (code 50011), retrying", "attempt", attempt, "wait", backoff)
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

		return body, nil
	}
}

type response struct {
	Code string           `json:"code"`
	Msg  string           `json:"msg"`
	Data []instrumentInfo `json:"data"`
}

type instrumentInfo struct {
	InstID     string `json:"instId"`
	InstFamily string `json:"instFamily"`
	SettleCcy  string `json:"settleCcy"`
	CtType     string `json:"ctType"`
	State      string `json:"state"`
	TickSz     string `json:"tickSz"`
	CtVal      string `json:"ctVal"`
}
