package linear

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	"warden/exchange-clients/bybit"
	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
)

type TickerStream struct {
	baseURL string
	mu      sync.Mutex
	conn    *client.WSConn
	errCh   chan error
}

func NewTickerStream(cfg config.MarketConfig) *TickerStream {
	return &TickerStream{baseURL: cfg.WsBaseURL}
}

func (s *TickerStream) Subscribe(ctx context.Context, symbols []string) (<-chan TickerUpdate, error) {
	args := make([]string, 0, len(symbols))
	for _, sym := range symbols {
		args = append(args, fmt.Sprintf("tickers.%s", sym))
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

	ch := make(chan TickerUpdate, 64)
	go s.readLoop(ctx, conn, ch)
	return ch, nil
}

func (s *TickerStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
}

func (s *TickerStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- TickerUpdate) {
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

		var raw tickerMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("ticker: unmarshal failed", "error", err)
			continue
		}
		if raw.Topic == "" {
			continue
		}

		parts := strings.SplitN(raw.Topic, ".", 2)
		if len(parts) < 2 {
			continue
		}
		symbol := parts[1]

		var update TickerUpdate
		update.Symbol = symbol

		if raw.Data.LastPrice != "" {
			v, err := strconv.ParseFloat(raw.Data.LastPrice, 64)
			if err != nil {
				slog.Warn("ticker: parse lastPrice failed", "symbol", symbol, "error", err)
				continue
			}
			update.LastPrice = v
		}

		if raw.Data.Turnover24h != "" {
			v, err := strconv.ParseFloat(raw.Data.Turnover24h, 64)
			if err != nil {
				slog.Warn("ticker: parse turnover24h failed", "symbol", symbol, "error", err)
				continue
			}
			update.Turnover24h = v
		}

		if raw.Data.Price24hPcnt != "" {
			v, err := strconv.ParseFloat(raw.Data.Price24hPcnt, 64)
			if err != nil {
				slog.Warn("ticker: parse price24hPcnt failed", "symbol", symbol, "error", err)
				continue
			}
			update.Price24hPcnt = v
		}

		select {
		case ch <- update:
		case <-ctx.Done():
			return
		}
	}
}

func (s *TickerStream) Conn() *client.WSConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn
}

func (s *TickerStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		err := s.conn.Close()
		s.conn = nil
		return err
	}
	return nil
}

type tickerMessage struct {
	Topic string     `json:"topic"`
	Type  string     `json:"type"`
	Data  tickerData `json:"data"`
}

type tickerData struct {
	LastPrice    string `json:"lastPrice"`
	Turnover24h  string `json:"turnover24h"`
	Price24hPcnt string `json:"price24hPcnt"`
}
