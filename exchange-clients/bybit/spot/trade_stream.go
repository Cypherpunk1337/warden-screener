package spot

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"warden/exchange-clients/bybit"
	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
)

type Trade struct {
	Symbol    string
	Price     float64
	Qty       float64
	Side      string
	Timestamp time.Time
}

type TradeStream struct {
	baseURL string
	mu      sync.Mutex
	conn    *client.WSConn
	errCh   chan error
}

func NewTradeStream(cfg config.MarketConfig) *TradeStream {
	return &TradeStream{baseURL: cfg.WsBaseURL}
}

func (s *TradeStream) Subscribe(ctx context.Context, symbols []string) (<-chan Trade, error) {
	args := make([]string, 0, len(symbols))
	for _, sym := range symbols {
		args = append(args, fmt.Sprintf("publicTrade.%s", sym))
	}

	conn, err := dialAndSubscribe(ctx, s.baseURL, args)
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

	ch := make(chan Trade, client.StreamBuffer)
	go s.readLoop(ctx, conn, ch)
	return ch, nil
}

func (s *TradeStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
}

func (s *TradeStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- Trade) {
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

		var raw tradeMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("trade: unmarshal failed", "error", err)
			continue
		}
		if raw.Topic == "" || len(raw.Data) == 0 {
			continue
		}

		parts := strings.SplitN(raw.Topic, ".", 2)
		if len(parts) < 2 {
			continue
		}

		for _, t := range raw.Data {
			price, err := strconv.ParseFloat(t.Price, 64)
			if err != nil {
				slog.Warn("trade: parse price failed", "symbol", t.Symbol, "error", err)
				continue
			}
			qty, err := strconv.ParseFloat(t.Qty, 64)
			if err != nil {
				slog.Warn("trade: parse qty failed", "symbol", t.Symbol, "error", err)
				continue
			}

			select {
			case ch <- Trade{
				Symbol:    t.Symbol,
				Price:     price,
				Qty:       qty,
				Side:      t.Side,
				Timestamp: time.UnixMilli(t.Timestamp),
			}:
			case <-ctx.Done():
				return
			}
		}
	}
}

func (s *TradeStream) Conn() *client.WSConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn
}

func (s *TradeStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		err := s.conn.Close()
		s.conn = nil
		return err
	}
	return nil
}

type tradeMessage struct {
	Topic string      `json:"topic"`
	Type  string      `json:"type"`
	Ts    int64       `json:"ts"`
	Data  []tradeData `json:"data"`
}

type tradeData struct {
	Timestamp int64  `json:"T"`
	Symbol    string `json:"s"`
	Side      string `json:"S"`
	Qty       string `json:"v"`
	Price     string `json:"p"`
}
