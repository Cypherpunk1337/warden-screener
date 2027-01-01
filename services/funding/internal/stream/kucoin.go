package stream

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"warden/exchange-clients/config"
	"warden/exchange-clients/kucoin/futures"
)

type KucoinStreamManager struct {
	wsURL    string
	onUpdate func(symbol string, rate float64, nextFundingTime int64)

	mu  sync.Mutex
	ctx context.Context
}

func NewKucoinStreamManager(wsURL string, onUpdate func(symbol string, rate float64, nextFundingTime int64)) *KucoinStreamManager {
	return &KucoinStreamManager{
		wsURL:    wsURL,
		onUpdate: onUpdate,
	}
}

func (m *KucoinStreamManager) Run(ctx context.Context) {
	m.mu.Lock()
	m.ctx = ctx
	m.mu.Unlock()

	slog.Info("kucoin funding stream starting")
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
		if time.Since(start) > 10*time.Second {
			backoff = time.Second
		}
		slog.Error("kucoin funding stream disconnected", "error", err, "backoff", backoff)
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

func (m *KucoinStreamManager) AddSymbol(_ context.Context, _ string) {}

func (m *KucoinStreamManager) RemoveSymbol(_ string) {}

func (m *KucoinStreamManager) streamOnce(ctx context.Context, retry bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	stream := futures.NewFundingStream(config.MarketConfig{WsBaseURL: m.wsURL})
	ch, err := stream.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	if retry {
		slog.Info("kucoin funding stream reconnected")
	}
	defer stream.Close()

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
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
