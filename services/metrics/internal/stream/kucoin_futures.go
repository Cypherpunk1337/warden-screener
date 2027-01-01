package stream

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"warden/exchange-clients/config"
	kucoinfutures "warden/exchange-clients/kucoin/futures"
)

type KucoinFuturesTickerPoller struct {
	api       *kucoinfutures.API
	interval  time.Duration
	isTrading func(symbol string) bool
	onTicker  func(symbol string, turnover24h, price24hPcnt float64)
}

func NewKucoinFuturesTickerPoller(baseURL string, interval time.Duration, isTrading func(symbol string) bool, onTicker func(symbol string, turnover24h, price24hPcnt float64)) *KucoinFuturesTickerPoller {
	return &KucoinFuturesTickerPoller{
		api:       kucoinfutures.NewAPI(config.MarketConfig{BaseURL: baseURL}, &http.Client{Timeout: interval}),
		interval:  interval,
		isTrading: isTrading,
		onTicker:  onTicker,
	}
}

func (p *KucoinFuturesTickerPoller) Run(ctx context.Context) {
	slog.Info("kucoin futures ticker poller starting", "interval", p.interval)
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

func (p *KucoinFuturesTickerPoller) poll(ctx context.Context) {
	tickers, err := p.api.FetchMarketTickers(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("kucoin futures ticker poll failed", "error", err)
		}
		return
	}
	for _, t := range tickers {
		if p.isTrading(t.Symbol) {
			p.onTicker(t.Symbol, t.QuoteVolume, t.Change24h)
		}
	}
}
