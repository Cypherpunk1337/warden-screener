package stream

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"warden/exchange-clients/binance/futures"
	"warden/exchange-clients/config"
)

const binanceReconnectInterval = 23 * time.Hour

type BinanceStreamManager struct {
	wsURL    string
	onUpdate func(symbol string, rate float64, nextFundingTime int64)

	mu  sync.Mutex
	ctx context.Context
}

func NewBinanceStreamManager(wsURL string, onUpdate func(symbol string, rate float64, nextFundingTime int64)) *BinanceStreamManager {
	return &BinanceStreamManager{
		wsURL:    wsURL,
		onUpdate: onUpdate,
	}
}

func (m *BinanceStreamManager) Run(ctx context.Context) {
	m.mu.Lock()
	m.ctx = ctx
	m.mu.Unlock()

	slog.Info("binance funding stream starting")
	m.run(ctx)
	<-ctx.Done()
}

func (m *BinanceStreamManager) AddSymbol(_ context.Context, _ string) {}

func (m *BinanceStreamManager) RemoveSymbol(_ string) {}

func (m *BinanceStreamManager) run(ctx context.Context) {
	go func() {
		backoff := time.Second
		retry := false
		for {
			if ctx.Err() != nil {
				return
			}
			start := time.Now()
			err := m.streamOnce(ctx, retry)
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
			slog.Error("binance funding stream disconnected", "error", err, "backoff", backoff)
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
	}()
}

func (m *BinanceStreamManager) streamOnce(ctx context.Context, retry bool) error {
	stream := futures.NewFundingStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("binance funding stream reconnected")
	}
	defer stream.Close()

	reconnect := time.After(binanceReconnectInterval)

	for {
		select {
		case update, ok := <-ch:
			if !ok {
				select {
				case err := <-stream.Err():
					return err
				default:
					return fmt.Errorf("stream closed")
				}
			}
			m.onUpdate(update.Symbol, update.Rate, update.NextFundingTime)
		case err := <-stream.Err():
			return err
		case <-reconnect:
			slog.Info("binance funding proactive reconnect")
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
