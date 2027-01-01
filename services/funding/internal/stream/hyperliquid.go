package stream

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"warden/exchange-clients/config"
	"warden/exchange-clients/hyperliquid/futures"
)

type HyperliquidPoller struct {
	api      *futures.API
	interval time.Duration
	onUpdate func(symbol string, rate float64, nextFundingTime int64)
}

func NewHyperliquidPoller(baseURL string, interval time.Duration, onUpdate func(symbol string, rate float64, nextFundingTime int64)) *HyperliquidPoller {
	return &HyperliquidPoller{
		api:      futures.NewAPI(config.MarketConfig{BaseURL: baseURL}, &http.Client{Timeout: interval}),
		interval: interval,
		onUpdate: onUpdate,
	}
}

func (p *HyperliquidPoller) Run(ctx context.Context) {
	slog.Info("hyperliquid funding poller starting", "interval", p.interval)
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()
	for {
		p.poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (p *HyperliquidPoller) AddSymbol(_ context.Context, _ string) {}

func (p *HyperliquidPoller) RemoveSymbol(_ string) {}

func (p *HyperliquidPoller) poll(ctx context.Context) {
	rates, err := p.api.FetchFundingRates(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("hyperliquid funding poll failed", "error", err)
		}
		return
	}
	for _, r := range rates {
		p.onUpdate(r.Symbol, r.Rate, r.NextFundingTime)
	}
}
