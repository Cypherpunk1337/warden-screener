package spot

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
	"warden/exchange-clients/okx"
)

type Trade struct {
	Symbol    string
	Price     float64
	Qty       float64
	Side      string
	Count     int
	Timestamp time.Time
}

type TradeStream struct {
	wsURL string
	mu    sync.Mutex
	conn  *client.WSConn
	errCh chan error
}

func NewTradeStream(cfg config.MarketConfig) *TradeStream {
	return &TradeStream{wsURL: cfg.WsBaseURL}
}

func (s *TradeStream) Subscribe(ctx context.Context, symbols []string) (<-chan Trade, error) {
	args := make([]okx.SubArg, 0, len(symbols))
	for _, sym := range symbols {
		args = append(args, okx.SubArg{Channel: "trades", InstId: sym})
	}

	conn, err := okx.DialAndSubscribe(ctx, s.wsURL, args)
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

func (s *TradeStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- Trade) {
	defer close(ch)
	for {
		data, err := okx.ReadMessage(conn)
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
			slog.Warn("okx trade: unmarshal failed", "error", err)
			continue
		}
		if raw.Arg.Channel != "trades" || len(raw.Data) == 0 {
			continue
		}

		for _, t := range raw.Data {
			price, err := strconv.ParseFloat(t.Px, 64)
			if err != nil {
				slog.Warn("okx trade: parse price failed", "symbol", t.InstId, "error", err)
				continue
			}
			qty, err := strconv.ParseFloat(t.Sz, 64)
			if err != nil {
				slog.Warn("okx trade: parse qty failed", "symbol", t.InstId, "error", err)
				continue
			}
			tsMs, err := strconv.ParseInt(t.Ts, 10, 64)
			if err != nil {
				slog.Warn("okx trade: parse ts failed", "symbol", t.InstId, "error", err)
				continue
			}
			count := 1
			if t.Count != "" {
				if c, err := strconv.Atoi(t.Count); err == nil && c > 0 {
					count = c
				}
			}

			select {
			case ch <- Trade{
				Symbol:    t.InstId,
				Price:     price,
				Qty:       qty,
				Side:      t.Side,
				Count:     count,
				Timestamp: time.UnixMilli(tsMs),
			}:
			case <-ctx.Done():
				return
			}
		}
	}
}

type tradeMessage struct {
	Arg  tradeArg    `json:"arg"`
	Data []tradeData `json:"data"`
}

type tradeArg struct {
	Channel string `json:"channel"`
	InstId  string `json:"instId"`
}

type tradeData struct {
	InstId  string `json:"instId"`
	TradeId string `json:"tradeId"`
	Px      string `json:"px"`
	Sz      string `json:"sz"`
	Side    string `json:"side"`
	Ts      string `json:"ts"`
	Count   string `json:"count"`
}
