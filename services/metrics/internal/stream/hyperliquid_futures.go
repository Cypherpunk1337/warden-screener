package stream

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"warden/exchange-clients/config"
	hlfutures "warden/exchange-clients/hyperliquid/futures"
)

type HyperliquidFuturesTickerPoller struct {
	api       *hlfutures.API
	interval  time.Duration
	isTrading func(symbol string) bool
	onTicker  func(symbol string, turnover24h, price24hPcnt float64)
}

func NewHyperliquidFuturesTickerPoller(baseURL string, interval time.Duration, isTrading func(symbol string) bool, onTicker func(symbol string, turnover24h, price24hPcnt float64)) *HyperliquidFuturesTickerPoller {
	return &HyperliquidFuturesTickerPoller{
		api:       hlfutures.NewAPI(config.MarketConfig{BaseURL: baseURL}, &http.Client{Timeout: interval}),
		interval:  interval,
		isTrading: isTrading,
		onTicker:  onTicker,
	}
}

func (p *HyperliquidFuturesTickerPoller) Run(ctx context.Context) {
	slog.Info("hyperliquid futures ticker poller starting", "interval", p.interval)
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

func (p *HyperliquidFuturesTickerPoller) poll(ctx context.Context) {
	tickers, err := p.api.FetchMarketTickers(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("hyperliquid futures ticker poll failed", "error", err)
		}
		return
	}
	for _, t := range tickers {
		if p.isTrading(t.Symbol) {
			p.onTicker(t.Symbol, t.QuoteVolume, t.Change24h)
		}
	}
}
