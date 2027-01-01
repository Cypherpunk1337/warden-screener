package futures

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"sync"

	"warden/exchange-clients/bitget"
	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
)

type KlineStream struct {
	baseURL string
	proxy   *url.URL
	mu      sync.Mutex
	conn    *client.WSConn
	errCh   chan error
}

func NewKlineStream(cfg config.MarketConfig) *KlineStream {
	return &KlineStream{baseURL: cfg.WsBaseURL, proxy: cfg.WsProxy}
}

func (s *KlineStream) Subscribe(ctx context.Context, symbols []string, intervals []string) (<-chan KlineUpdate, error) {
	byChannel := make(map[string]string, len(intervals))
	args := make([]bitget.Arg, 0, len(symbols)*len(intervals))
	for _, interval := range intervals {
		iv, ok := klineIntervals[interval]
		if !ok {
			return nil, fmt.Errorf("unsupported interval: %s", interval)
		}
		byChannel[iv.channel] = interval
		for _, sym := range symbols {
			args = append(args, bitget.Arg{InstType: "USDT-FUTURES", Channel: iv.channel, InstId: sym})
		}
	}

	conn, err := bitget.DialAndSubscribeVia(ctx, s.baseURL, s.proxy, args)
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
	go s.readLoop(ctx, conn, ch, errCh, byChannel)
	return ch, nil
}

func (s *KlineStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
}

type klineKey struct {
	channel string
	symbol  string
}

func (s *KlineStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- KlineUpdate, errCh chan<- error, byChannel map[string]string) {
	defer close(ch)
	pending := make(map[klineKey]Kline)
	for {
		data, err := bitget.ReadMessage(conn)
		if err != nil {
			select {
			case errCh <- err:
			default:
			}
			return
		}
		if data == nil {
			continue
		}
		msg, ok := decodeKlineMessage(data)
		if !ok {
			slog.Warn("bitget futures kline: decode failed", "size", len(data))
			continue
		}
		interval, ok := byChannel[msg.Arg.Channel]
		if !ok || len(msg.Data) == 0 {
			continue
		}
		ms := klineIntervals[interval].ms
		key := klineKey{channel: msg.Arg.Channel, symbol: msg.Arg.InstId}
		for _, row := range msg.Data {
			k, err := parseKlineFields(row, ms)
			if err != nil {
				slog.Warn("bitget futures kline: parse failed", "symbol", msg.Arg.InstId, "error", err)
				continue
			}
			prev, exists := pending[key]
			if exists && k.OpenTime < prev.OpenTime {
				continue
			}
			pending[key] = k
			if !exists || k.OpenTime == prev.OpenTime {
				continue
			}
			select {
			case ch <- KlineUpdate{Symbol: msg.Arg.InstId, Interval: interval, Kline: prev, IsClosed: true}:
			case <-ctx.Done():
				return
			}
		}
	}
}

func (s *KlineStream) Conn() *client.WSConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn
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
