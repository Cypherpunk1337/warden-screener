package stream

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	bitgetspot "warden/exchange-clients/bitget/spot"
	"warden/exchange-clients/config"
)

type BitgetSpotTickerPoller struct {
	api       *bitgetspot.API
	interval  time.Duration
	isTrading func(symbol string) bool
	onTicker  func(symbol string, turnover24h, price24hPcnt float64)
}

func NewBitgetSpotTickerPoller(baseURL string, interval time.Duration, isTrading func(symbol string) bool, onTicker func(symbol string, turnover24h, price24hPcnt float64)) *BitgetSpotTickerPoller {
	return &BitgetSpotTickerPoller{
		api:       bitgetspot.NewAPI(config.MarketConfig{BaseURL: baseURL}, &http.Client{Timeout: interval}),
		interval:  interval,
		isTrading: isTrading,
		onTicker:  onTicker,
	}
}

func (p *BitgetSpotTickerPoller) Run(ctx context.Context) {
	slog.Info("bitget spot ticker poller starting", "interval", p.interval)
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

func (p *BitgetSpotTickerPoller) poll(ctx context.Context) {
	tickers, err := p.api.FetchMarketTickers(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("bitget spot ticker poll failed", "error", err)
		}
		return
	}
	for _, t := range tickers {
		if p.isTrading(t.Symbol) {
			p.onTicker(t.Symbol, t.QuoteVolume, t.Change24h)
		}
	}
}
