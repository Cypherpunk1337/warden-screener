package spot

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
	baseURL    string
	httpClient *http.Client
}

func NewAPI(cfg config.MarketConfig, httpClient *http.Client) *API {
	return &API{
		baseURL:    cfg.BaseURL,
		httpClient: httpClient,
	}
}

func (a *API) FetchInstruments(ctx context.Context) (*ExchangeInfo, error) {
	body, err := a.get(ctx, a.baseURL+"/api/v5/public/instruments?instType=SPOT")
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
			InstID:   s.InstID,
			BaseCcy:  s.BaseCcy,
			QuoteCcy: s.QuoteCcy,
			State:    s.State,
			TickSz:   s.TickSz,
		})
	}
	return &ExchangeInfo{Symbols: symbols}, nil
}

func (a *API) get(ctx context.Context, url string) ([]byte, error) {
	backoff := time.Second
	for attempt := 0; ; attempt++ {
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
			slog.Warn("okx spot rate-limited or server error, retrying",
				"attempt", attempt, "status", resp.StatusCode, "backoff", backoff)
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
		return body, nil
	}
}

type response struct {
	Code string           `json:"code"`
	Msg  string           `json:"msg"`
	Data []instrumentInfo `json:"data"`
}

type instrumentInfo struct {
	InstID   string `json:"instId"`
	BaseCcy  string `json:"baseCcy"`
	QuoteCcy string `json:"quoteCcy"`
	State    string `json:"state"`
	TickSz   string `json:"tickSz"`
}
