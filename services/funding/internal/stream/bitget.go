package stream

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"warden/exchange-clients/bitget/futures"
	"warden/exchange-clients/config"
)

type BitgetPoller struct {
	api      *futures.API
	interval time.Duration
	onUpdate func(symbol string, rate float64, nextFundingTime int64)
}

func NewBitgetPoller(baseURL string, interval time.Duration, onUpdate func(symbol string, rate float64, nextFundingTime int64)) *BitgetPoller {
	return &BitgetPoller{
		api:      futures.NewAPI(config.MarketConfig{BaseURL: baseURL}, &http.Client{Timeout: interval}),
		interval: interval,
		onUpdate: onUpdate,
	}
}

func (p *BitgetPoller) Run(ctx context.Context) {
	slog.Info("bitget funding poller starting", "interval", p.interval)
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

func (p *BitgetPoller) AddSymbol(_ context.Context, _ string) {}

func (p *BitgetPoller) RemoveSymbol(_ string) {}

func (p *BitgetPoller) poll(ctx context.Context) {
	rates, err := p.api.FetchFundingRates(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("bitget funding poll failed", "error", err)
		}
		return
	}
	for _, r := range rates {
		p.onUpdate(r.Symbol, r.Rate, r.NextFundingTime)
	}
}
