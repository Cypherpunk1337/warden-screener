package futures

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"warden/exchange-clients/bitget"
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
	args := make([]bitget.Arg, 0, len(symbols))
	for _, sym := range symbols {
		args = append(args, bitget.Arg{
			InstType: "USDT-FUTURES",
			Channel:  "trade",
			InstId:   sym,
		})
	}

	conn, err := bitget.DialAndSubscribe(ctx, s.baseURL, args)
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
		data, err := bitget.ReadMessage(conn)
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
			slog.Warn("bitget futures trade: unmarshal failed", "error", err)
			continue
		}
		if raw.Action != "update" || len(raw.Data) == 0 {
			continue
		}

		for _, t := range raw.Data {
			price, err := strconv.ParseFloat(t.Price, 64)
			if err != nil {
				slog.Warn("bitget futures trade: parse price failed", "symbol", raw.Arg.InstId, "error", err)
				continue
			}
			qty, err := strconv.ParseFloat(t.Size, 64)
			if err != nil {
				slog.Warn("bitget futures trade: parse qty failed", "symbol", raw.Arg.InstId, "error", err)
				continue
			}
			ts, _ := strconv.ParseInt(t.Ts, 10, 64)

			select {
			case ch <- Trade{
				Symbol:    raw.Arg.InstId,
				Price:     price,
				Qty:       qty,
				Side:      t.Side,
				Timestamp: time.UnixMilli(ts),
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
	Action string         `json:"action"`
	Arg    bitget.Arg     `json:"arg"`
	Data   []tradePayload `json:"data"`
}

type tradePayload struct {
	Ts      string `json:"ts"`
	Price   string `json:"price"`
	Size    string `json:"size"`
	Side    string `json:"side"`
	TradeId string `json:"tradeId"`
}
