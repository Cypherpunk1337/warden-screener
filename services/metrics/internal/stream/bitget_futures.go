package stream

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	bitgetfutures "warden/exchange-clients/bitget/futures"
	"warden/exchange-clients/config"
)

type BitgetFuturesTickerPoller struct {
	api       *bitgetfutures.API
	interval  time.Duration
	isTrading func(symbol string) bool
	onTicker  func(symbol string, turnover24h, price24hPcnt float64)
}

func NewBitgetFuturesTickerPoller(baseURL string, interval time.Duration, isTrading func(symbol string) bool, onTicker func(symbol string, turnover24h, price24hPcnt float64)) *BitgetFuturesTickerPoller {
	return &BitgetFuturesTickerPoller{
		api:       bitgetfutures.NewAPI(config.MarketConfig{BaseURL: baseURL}, &http.Client{Timeout: interval}),
		interval:  interval,
		isTrading: isTrading,
		onTicker:  onTicker,
	}
}

func (p *BitgetFuturesTickerPoller) Run(ctx context.Context) {
	slog.Info("bitget futures ticker poller starting", "interval", p.interval)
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

func (p *BitgetFuturesTickerPoller) poll(ctx context.Context) {
	tickers, err := p.api.FetchMarketTickers(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("bitget futures ticker poll failed", "error", err)
		}
		return
	}
	for _, t := range tickers {
		if p.isTrading(t.Symbol) {
			p.onTicker(t.Symbol, t.QuoteVolume, t.Change24h)
		}
	}
}
