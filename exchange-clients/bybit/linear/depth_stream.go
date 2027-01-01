package linear

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"sync"

	"warden/exchange-clients/bybit"
	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
)

type DepthStream struct {
	baseURL string
	mu      sync.Mutex
	conn    *client.WSConn
	errCh   chan error
}

func NewDepthStream(cfg config.MarketConfig) *DepthStream {
	return &DepthStream{baseURL: cfg.WsBaseURL}
}

func (s *DepthStream) Subscribe(ctx context.Context, symbols []string) (<-chan DepthUpdate, error) {
	args := make([]string, 0, len(symbols))
	for _, sym := range symbols {
		args = append(args, fmt.Sprintf("orderbook.1000.%s", sym))
	}

	conn, err := bybit.DialAndSubscribe(ctx, s.baseURL, args)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.conn != nil {
		s.conn.Close()
	}
	s.conn = conn
	s.errCh = make(chan error, client.StreamBuffer)
	s.mu.Unlock()

	ch := make(chan DepthUpdate, client.StreamBuffer)
	go s.readLoop(ctx, conn, ch)
	return ch, nil
}

func (s *DepthStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
}

func (s *DepthStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- DepthUpdate) {
	defer close(ch)
	for {
		data, err := bybit.ReadMessage(conn)
		if err != nil {
			select {
			case s.errCh <- err:
			default:
			}
			return
		}
		if data == nil {
			continue
		}

		var raw depthMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("depth: unmarshal failed", "error", err)
			continue
		}
		if raw.Topic == "" || raw.Data.Symbol == "" {
			continue
		}

		select {
		case ch <- DepthUpdate{
			Symbol:    raw.Data.Symbol,
			Type:      raw.Type,
			Bids:      parseLevels(raw.Data.Bids),
			Asks:      parseLevels(raw.Data.Asks),
			UpdateID:  raw.Data.UpdateID,
			Timestamp: raw.Timestamp,
		}:
		case <-ctx.Done():
			return
		}
	}
}

func (s *DepthStream) Conn() *client.WSConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn
}

func (s *DepthStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		err := s.conn.Close()
		s.conn = nil
		return err
	}
	return nil
}

type depthMessage struct {
	Topic     string    `json:"topic"`
	Type      string    `json:"type"`
	Timestamp int64     `json:"ts"`
	Data      depthData `json:"data"`
}

type depthData struct {
	Symbol   string     `json:"s"`
	Bids     [][]string `json:"b"`
	Asks     [][]string `json:"a"`
	UpdateID int64      `json:"u"`
}

func parseLevels(raw [][]string) []Level {
	levels := make([]Level, 0, len(raw))
	for _, r := range raw {
		if len(r) < 2 {
			continue
		}
		price, err := strconv.ParseFloat(r[0], 64)
		if err != nil {
			slog.Warn("parseLevels: invalid price", "raw", r[0], "error", err)
			continue
		}
		qty, err := strconv.ParseFloat(r[1], 64)
		if err != nil {
			slog.Warn("parseLevels: invalid qty", "raw", r[1], "error", err)
			continue
		}
		levels = append(levels, Level{Price: price, Qty: qty})
	}
	return levels
}
