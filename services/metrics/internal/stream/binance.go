package stream

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"warden/exchange-clients/binance/futures"
	"warden/exchange-clients/config"
)

const binanceReconnectInterval = 23 * time.Hour

type BinanceTickerManager struct {
	wsURL    string
	onTicker func(symbol string, quoteVolume, priceChangePercent float64, tradeCount24h int64)
}

func NewBinanceTickerManager(wsURL string, onTicker func(symbol string, quoteVolume, priceChangePercent float64, tradeCount24h int64)) *BinanceTickerManager {
	return &BinanceTickerManager{
		wsURL:    wsURL,
		onTicker: onTicker,
	}
}

func (m *BinanceTickerManager) Run(ctx context.Context) {
	slog.Info("binance all-ticker stream starting")

	backoff := time.Second
	retry := false
	for {
		if ctx.Err() != nil {
			return
		}
		start := time.Now()
		err := m.stream(ctx, retry)
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			backoff = time.Second
			continue
		}
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		slog.Error("binance all-ticker stream disconnected", "error", err, "backoff", backoff)
		retry = true
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > 60*time.Second {
			backoff = 60 * time.Second
		}
	}
}

func (m *BinanceTickerManager) stream(ctx context.Context, retry bool) error {
	s := futures.NewAllTickerStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := s.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("binance all-ticker stream reconnected")
	}
	defer s.Close()

	reconnect := time.After(binanceReconnectInterval)

	for {
		select {
		case update, ok := <-ch:
			if !ok {
				select {
				case err := <-s.Err():
					return err
				default:
					return fmt.Errorf("stream closed")
				}
			}
			m.onTicker(update.Symbol, update.QuoteVolume, update.PriceChangePercent, update.TradeCount24h)
		case err := <-s.Err():
			return err
		case <-reconnect:
			slog.Info("binance all-ticker proactive reconnect")
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
