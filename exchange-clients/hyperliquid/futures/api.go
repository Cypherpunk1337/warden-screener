package futures

import (
	"bytes"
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

const infoPath = "/info"

type API struct {
	baseURL    string
	httpClient *http.Client
}

func NewAPI(cfg config.MarketConfig, httpClient *http.Client) *API {
	return &API{baseURL: cfg.BaseURL, httpClient: httpClient}
}

func (a *API) post(ctx context.Context, body any) ([]byte, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	backoff := time.Second
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+infoPath, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := a.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		raw, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			slog.Warn("hyperliquid rate limited, retrying", "attempt", attempt, "backoff", backoff)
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
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(raw))
		}
		return raw, nil
	}
}

func (a *API) FetchSymbols(ctx context.Context) (*ExchangeInfo, error) {
	raw, err := a.post(ctx, map[string]string{"type": "meta"})
	if err != nil {
		return nil, fmt.Errorf("fetch meta: %w", err)
	}
	return ParseSymbols(raw)
}

func ParseSymbols(raw []byte) (*ExchangeInfo, error) {
	var meta metaResponse
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, fmt.Errorf("parse meta: %w", err)
	}
	symbols := make([]SymbolInfo, 0, len(meta.Universe))
	for _, asset := range meta.Universe {
		if asset.Name == "" {
			continue
		}
		symbols = append(symbols, SymbolInfo{
			Symbol:     asset.Name,
			Base:       asset.Name,
			TickSize:   TickSize(asset.SzDecimals),
			Status:     assetStatus(asset.IsDelisted),
			SzDecimals: asset.SzDecimals,
		})
	}
	return &ExchangeInfo{Symbols: symbols}, nil
}

func (a *API) FetchMarketTickers(ctx context.Context) ([]MarketTicker, error) {
	raw, err := a.post(ctx, map[string]string{"type": "metaAndAssetCtxs"})
	if err != nil {
		return nil, fmt.Errorf("fetch metaAndAssetCtxs: %w", err)
	}
	return ParseMarketTickers(raw)
}

func ParseMarketTickers(raw []byte) ([]MarketTicker, error) {
	universe, ctxs, err := parseMetaAndCtxs(raw)
	if err != nil {
		return nil, err
	}
	tickers := make([]MarketTicker, 0, len(universe))
	for i, asset := range universe {
		if i >= len(ctxs) || asset.IsDelisted {
			continue
		}
		ctx := ctxs[i]
		last := parseFloat(ctx.MidPx)
		if last == 0 {
			last = parseFloat(ctx.MarkPx)
		}
		prev := parseFloat(ctx.PrevDayPx)
		change := 0.0
		if prev > 0 && last > 0 {
			change = (last - prev) / prev
		}
		tickers = append(tickers, MarketTicker{
			Symbol:      asset.Name,
			LastPrice:   last,
			QuoteVolume: parseFloat(ctx.DayNtlVlm),
			Change24h:   change,
		})
	}
	return tickers, nil
}

func (a *API) FetchFundingRates(ctx context.Context) ([]FundingUpdate, error) {
	raw, err := a.post(ctx, map[string]string{"type": "metaAndAssetCtxs"})
	if err != nil {
		return nil, fmt.Errorf("fetch metaAndAssetCtxs: %w", err)
	}
	return ParseFundingRates(raw, time.Now())
}

func ParseFundingRates(raw []byte, now time.Time) ([]FundingUpdate, error) {
	universe, ctxs, err := parseMetaAndCtxs(raw)
	if err != nil {
		return nil, err
	}
	next := NextFundingTime(now)
	rates := make([]FundingUpdate, 0, len(universe))
	for i, asset := range universe {
		if i >= len(ctxs) || asset.IsDelisted || ctxs[i].Funding == "" {
			continue
		}
		rates = append(rates, FundingUpdate{
			Symbol:          asset.Name,
			Rate:            parseFloat(ctxs[i].Funding),
			NextFundingTime: next,
		})
	}
	return rates, nil
}

func (a *API) FetchServerTime(ctx context.Context) (int64, error) {
	raw, err := a.post(ctx, map[string]string{"type": "exchangeStatus"})
	if err != nil {
		return 0, fmt.Errorf("fetch exchangeStatus: %w", err)
	}
	var status struct {
		Time int64 `json:"time"`
	}
	if err := json.Unmarshal(raw, &status); err != nil {
		return 0, fmt.Errorf("parse exchangeStatus: %w", err)
	}
	return status.Time, nil
}

func parseMetaAndCtxs(raw []byte) ([]universeAsset, []assetCtx, error) {
	var parts []json.RawMessage
	if err := json.Unmarshal(raw, &parts); err != nil {
		return nil, nil, fmt.Errorf("parse metaAndAssetCtxs: %w", err)
	}
	if len(parts) < 2 {
		return nil, nil, fmt.Errorf("parse metaAndAssetCtxs: got %d parts", len(parts))
	}
	var meta metaResponse
	if err := json.Unmarshal(parts[0], &meta); err != nil {
		return nil, nil, fmt.Errorf("parse meta: %w", err)
	}
	var ctxs []assetCtx
	if err := json.Unmarshal(parts[1], &ctxs); err != nil {
		return nil, nil, fmt.Errorf("parse asset ctxs: %w", err)
	}
	return meta.Universe, ctxs, nil
}

func assetStatus(delisted bool) string {
	if delisted {
		return StatusDelisted
	}
	return StatusTrading
}

func parseFloat(raw string) float64 {
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0
	}
	return v
}

type metaResponse struct {
	Universe []universeAsset `json:"universe"`
}

type universeAsset struct {
	Name       string `json:"name"`
	SzDecimals int    `json:"szDecimals"`
	IsDelisted bool   `json:"isDelisted"`
}

type assetCtx struct {
	Funding      string `json:"funding"`
	OpenInterest string `json:"openInterest"`
	PrevDayPx    string `json:"prevDayPx"`
	DayNtlVlm    string `json:"dayNtlVlm"`
	MarkPx       string `json:"markPx"`
	MidPx        string `json:"midPx"`
}
