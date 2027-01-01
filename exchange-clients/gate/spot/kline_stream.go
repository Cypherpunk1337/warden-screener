package spot

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
	"warden/exchange-clients/gate"
)

type KlineStream struct {
	wsURL string
	mu    sync.Mutex
	conn  *client.WSConn
	errCh chan error
}

func NewKlineStream(cfg config.MarketConfig) *KlineStream { return &KlineStream{wsURL: cfg.WsBaseURL} }
func (s *KlineStream) Subscribe(ctx context.Context, symbols []string, interval string) (<-chan KlineUpdate, error) {
	ms := IntervalMs(interval)
	if ms == 0 {
		return nil, fmt.Errorf("unsupported interval: %s", interval)
	}
	conn, err := gate.DialAndSubscribe(ctx, s.wsURL, "spot.candlesticks", nil, "spot")
	if err != nil {
		return nil, err
	}
	for _, symbol := range symbols {
		if err := gate.Subscribe(conn, "spot.candlesticks", []string{interval, symbol}); err != nil {
			conn.Close()
			return nil, err
		}
	}
	s.mu.Lock()
	if s.conn != nil {
		s.conn.Close()
	}
	s.conn = conn
	errors := make(chan error, client.StreamBuffer)
	s.errCh = errors
	s.mu.Unlock()
	ch := make(chan KlineUpdate, 64)
	go s.readLoop(ctx, conn, ch, errors, interval, ms)
	return ch, nil
}
func (s *KlineStream) Err() <-chan error    { s.mu.Lock(); defer s.mu.Unlock(); return s.errCh }
func (s *KlineStream) Conn() *client.WSConn { s.mu.Lock(); defer s.mu.Unlock(); return s.conn }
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
func (s *KlineStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- KlineUpdate, errors chan<- error, interval string, ms int64) {
	defer close(ch)
	defer conn.Close()
	pending := make(map[string]KlineUpdate)
	closed := make(map[string]int64)
	send := func(update KlineUpdate) bool {
		select {
		case ch <- update:
			return true
		case <-ctx.Done():
			return false
		}
	}
	for {
		data, err := gate.ReadMessage(conn)
		if err != nil {
			select {
			case errors <- err:
			default:
			}
			return
		}
		if data == nil {
			continue
		}
		var message struct {
			Channel string          `json:"channel"`
			Event   string          `json:"event"`
			Result  json.RawMessage `json:"result"`
		}
		if json.Unmarshal(data, &message) != nil || message.Channel != "spot.candlesticks" || message.Event != "update" {
			continue
		}
		var row klineData
		if json.Unmarshal(message.Result, &row) != nil {
			continue
		}
		rows := []klineData{row}
		for _, row := range rows {
			prefix := interval + "_"
			if !strings.HasPrefix(row.Name, prefix) {
				continue
			}
			symbol := strings.TrimPrefix(row.Name, prefix)
			k, err := parseKline(row, ms)
			if err != nil {
				continue
			}
			if previous, ok := pending[symbol]; ok && previous.Kline.OpenTime < k.OpenTime && closed[symbol] < previous.Kline.OpenTime {
				previous.IsClosed = true
				if !send(previous) {
					return
				}
				closed[symbol] = previous.Kline.OpenTime
			}
			if k.OpenTime <= closed[symbol] {
				continue
			}
			update := KlineUpdate{Symbol: symbol, Interval: interval, Kline: k, IsClosed: row.Closed}
			if previous, ok := pending[symbol]; ok && previous.Kline.OpenTime > k.OpenTime {
				continue
			}
			pending[symbol] = update
			if !send(update) {
				return
			}
			if row.Closed {
				closed[symbol] = k.OpenTime
			}
		}
	}
}
