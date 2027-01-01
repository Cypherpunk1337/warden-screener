package futures

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
	"warden/exchange-clients/hyperliquid"
)

type KlineStream struct {
	wsURL string
	mu    sync.Mutex
	conn  *hyperliquid.Conn
	errCh chan error
}

func NewKlineStream(cfg config.MarketConfig) *KlineStream {
	return &KlineStream{wsURL: cfg.WsBaseURL}
}

func (s *KlineStream) Subscribe(ctx context.Context, symbols []string, intervals []string) (<-chan KlineUpdate, error) {
	subs := make([]hyperliquid.Subscription, 0, len(symbols)*len(intervals))
	for _, interval := range intervals {
		if !SupportedInterval(interval) {
			return nil, fmt.Errorf("unsupported interval: %s", interval)
		}
		for _, symbol := range symbols {
			subs = append(subs, hyperliquid.Subscription{Type: "candle", Coin: symbol, Interval: interval})
		}
	}

	conn, err := hyperliquid.Dial(ctx, s.wsURL)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	if s.conn != nil {
		s.conn.Close()
	}
	s.conn = conn
	s.errCh = make(chan error, client.StreamBuffer)
	errCh := s.errCh
	s.mu.Unlock()

	ch := make(chan KlineUpdate, client.StreamBuffer)
	go s.readLoop(ctx, conn, ch, errCh)
	go func() {
		if err := conn.Subscribe(ctx, subs); err != nil && ctx.Err() == nil {
			slog.Warn("hyperliquid kline: subscribe failed, closing connection", "error", err)
			conn.Close()
		}
	}()
	return ch, nil
}

func (s *KlineStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
}

func (s *KlineStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		err := s.conn.Close()
		s.conn = nil
		return err
	}
	return nil
}

type klineKey struct {
	symbol   string
	interval string
}

func (s *KlineStream) readLoop(ctx context.Context, conn *hyperliquid.Conn, ch chan<- KlineUpdate, errCh chan<- error) {
	defer close(ch)
	pending := make(map[klineKey]Kline)
	for {
		data, err := conn.ReadMessage()
		if err != nil {
			select {
			case errCh <- err:
			default:
			}
			return
		}
		if hyperliquid.ChannelOf(data) != "candle" {
			continue
		}
		var row candleRow
		if err := hyperliquid.DecodeData(data, &row); err != nil {
			slog.Warn("hyperliquid kline: unmarshal failed", "error", err)
			continue
		}
		kline, ok := row.toKline()
		if !ok || row.Symbol == "" || !SupportedInterval(row.Interval) {
			continue
		}
		key := klineKey{symbol: row.Symbol, interval: row.Interval}
		prev, exists := pending[key]
		if exists && kline.OpenTime < prev.OpenTime {
			continue
		}
		pending[key] = kline
		if exists && kline.OpenTime > prev.OpenTime {
			select {
			case ch <- KlineUpdate{Symbol: key.symbol, Interval: key.interval, Kline: prev, IsClosed: true}:
			case <-ctx.Done():
				return
			}
		}
		select {
		case ch <- KlineUpdate{Symbol: key.symbol, Interval: key.interval, Kline: kline}:
		case <-ctx.Done():
			return
		}
	}
}
