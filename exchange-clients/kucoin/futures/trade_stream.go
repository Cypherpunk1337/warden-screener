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
	"warden/exchange-clients/kucoin"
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
	conn  *kucoin.V2Conn
	errCh chan error
}

func NewTradeStream(cfg config.MarketConfig) *TradeStream {
	return &TradeStream{wsURL: cfg.WsBaseURL}
}

func (s *TradeStream) Subscribe(ctx context.Context, symbols []string) (<-chan Trade, error) {
	conn, err := kucoin.DialV2(ctx, s.wsURL)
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

	reqs := make([]kucoin.V2Request, len(symbols))
	for i, sym := range symbols {
		reqs[i] = kucoin.V2Request{Action: "SUBSCRIBE", Channel: "trade", TradeType: "FUTURES", Symbol: sym}
	}
	go func() {
		if err := conn.SendAll(ctx, reqs); err != nil && ctx.Err() == nil {
			slog.Warn("kucoin futures trade: subscribe failed, closing connection", "error", err)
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

func (s *TradeStream) readLoop(ctx context.Context, conn *kucoin.V2Conn, ch chan<- Trade, errCh chan<- error) {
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
		if data == nil {
			continue
		}
		trade, ok := parseTrade(data)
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

func parseTrade(data []byte) (Trade, bool) {
	var msg tradeMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		slog.Warn("kucoin futures trade: unmarshal failed", "error", err)
		return Trade{}, false
	}
	if msg.Type != "trade.FUTURES" || msg.Data.Symbol == "" {
		return Trade{}, false
	}
	price, err := strconv.ParseFloat(msg.Data.Price, 64)
	if err != nil {
		return Trade{}, false
	}
	qty, err := strconv.ParseFloat(msg.Data.Qty, 64)
	if err != nil {
		return Trade{}, false
	}
	return Trade{
		Symbol:    msg.Data.Symbol,
		Price:     price,
		Qty:       qty,
		Side:      msg.Data.Side,
		Timestamp: time.Unix(0, msg.Data.MatchTime),
	}, true
}

type tradeMessage struct {
	Type string           `json:"T"`
	Data tradeMessageData `json:"d"`
}

type tradeMessageData struct {
	Symbol    string `json:"s"`
	Side      string `json:"S"`
	Price     string `json:"p"`
	Qty       string `json:"q"`
	MatchTime int64  `json:"M"`
}
