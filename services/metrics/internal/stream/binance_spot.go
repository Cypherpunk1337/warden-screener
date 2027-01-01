package stream

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	binancespot "warden/exchange-clients/binance/spot"
	"warden/exchange-clients/config"
)

const binanceSpotReconnectInterval = 23 * time.Hour

type BinanceSpotTickerManager struct {
	wsURL    string
	onTicker func(symbol string, quoteVolume, priceChangePercent float64, tradeCount24h int64)
}

func NewBinanceSpotTickerManager(wsURL string, onTicker func(symbol string, quoteVolume, priceChangePercent float64, tradeCount24h int64)) *BinanceSpotTickerManager {
	return &BinanceSpotTickerManager{
		wsURL:    wsURL,
		onTicker: onTicker,
	}
}

func (m *BinanceSpotTickerManager) Run(ctx context.Context, symbols []string) {
	slog.Info("binance all-ticker stream starting")

	backoff := time.Second
	retry := false
	for {
		if ctx.Err() != nil {
			return
		}
		start := time.Now()
		err := m.stream(ctx, symbols, retry)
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

func (m *BinanceSpotTickerManager) stream(ctx context.Context, symbols []string, retry bool) error {
	s := binancespot.NewAllTickerStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := s.Subscribe(ctx, symbols)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("binance all-ticker stream reconnected")
	}
	defer s.Close()

	reconnect := time.After(binanceSpotReconnectInterval)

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
