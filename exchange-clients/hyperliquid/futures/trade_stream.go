package futures

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
	"warden/exchange-clients/hyperliquid"
)

const (
	SideBuy  = "buy"
	SideSell = "sell"
)

type Trade struct {
	Symbol    string
	Price     float64
	Qty       float64
	Side      string
	Timestamp time.Time
}

type TradeStream struct {
	wsURL string
	mu    sync.Mutex
	conn  *hyperliquid.Conn
	errCh chan error
}

func NewTradeStream(cfg config.MarketConfig) *TradeStream {
	return &TradeStream{wsURL: cfg.WsBaseURL}
}

func (s *TradeStream) Subscribe(ctx context.Context, symbols []string) (<-chan Trade, error) {
	subs := make([]hyperliquid.Subscription, len(symbols))
	for i, symbol := range symbols {
		subs[i] = hyperliquid.Subscription{Type: "trades", Coin: symbol}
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

	ch := make(chan Trade, client.StreamBuffer)
	go s.readLoop(ctx, conn, ch, errCh)
	go func() {
		if err := conn.Subscribe(ctx, subs); err != nil && ctx.Err() == nil {
			slog.Warn("hyperliquid trade: subscribe failed, closing connection", "error", err)
			conn.Close()
		}
	}()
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

func (s *TradeStream) readLoop(ctx context.Context, conn *hyperliquid.Conn, ch chan<- Trade, errCh chan<- error) {
	defer close(ch)
	for {
		data, err := conn.ReadMessage()
		if err != nil {
			select {
			case errCh <- err:
			default:
			}
			return
		}
		if hyperliquid.ChannelOf(data) != "trades" {
			continue
		}
		var rows []tradeRow
		if err := hyperliquid.DecodeData(data, &rows); err != nil {
			slog.Warn("hyperliquid trade: unmarshal failed", "error", err)
			continue
		}
		for _, row := range rows {
			trade, ok := row.toTrade()
			if !ok {
				continue
			}
			select {
			case ch <- trade:
			case <-ctx.Done():
				return
			}
		}
	}
}

type tradeRow struct {
	Coin string `json:"coin"`
	Side string `json:"side"`
	Px   string `json:"px"`
	Sz   string `json:"sz"`
	Time int64  `json:"time"`
}

func (r tradeRow) toTrade() (Trade, bool) {
	if r.Coin == "" || r.Time <= 0 {
		return Trade{}, false
	}
	price, err := strconv.ParseFloat(r.Px, 64)
	if err != nil {
		return Trade{}, false
	}
	qty, err := strconv.ParseFloat(r.Sz, 64)
	if err != nil {
		return Trade{}, false
	}
	return Trade{
		Symbol:    r.Coin,
		Price:     price,
		Qty:       qty,
		Side:      TradeSide(r.Side),
		Timestamp: time.UnixMilli(r.Time),
	}, true
}

func TradeSide(side string) string {
	if side == "B" {
		return SideBuy
	}
	return SideSell
}
