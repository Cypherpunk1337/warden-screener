package futures

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
	"warden/exchange-clients/gate"
)

type Trade struct {
	Symbol    string
	Price     float64
	Size      float64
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
	payload := make([]string, 0, len(symbols))
	payload = append(payload, symbols...)

	conn, err := gate.DialAndSubscribe(ctx, s.baseURL, "futures.trades", payload, "futures")
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.conn != nil {
		s.conn.Close()
	}
	s.conn = conn
	if s.errCh != nil {
		close(s.errCh)
	}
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
		data, err := gate.ReadMessage(conn)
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
		if len(raw.Result) == 0 {
			continue
		}

		for _, t := range raw.Result {
			price, err := strconv.ParseFloat(t.Price, 64)
			if err != nil {
				slog.Warn("trade: parse price failed", "symbol", t.Contract, "error", err)
				continue
			}

			select {
			case ch <- Trade{
				Symbol:    t.Contract,
				Price:     price,
				Size:      t.Size,
				Timestamp: time.UnixMilli(t.CreateTimeMs),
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
	Channel string        `json:"channel"`
	Result  []tradeResult `json:"result"`
}

type tradeResult struct {
	ID           int64   `json:"id"`
	CreateTimeMs int64   `json:"create_time_ms"`
	Contract     string  `json:"contract"`
	Size         float64 `json:"size"`
	Price        string  `json:"price"`
}
