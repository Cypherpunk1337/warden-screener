package futures

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"

	"warden/exchange-clients/bitget"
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
	args := make([]bitget.Arg, 0, len(symbols))
	for _, sym := range symbols {
		args = append(args, bitget.Arg{
			InstType: "USDT-FUTURES",
			Channel:  "ticker",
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

	ch := make(chan TickerUpdate, client.StreamBuffer)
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

		var raw tickerMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("ticker: unmarshal failed", "error", err)
			continue
		}
		if len(raw.Data) == 0 {
			continue
		}

		for _, t := range raw.Data {
			quoteVol, err := strconv.ParseFloat(t.QuoteVolume, 64)
			if err != nil {
				slog.Warn("ticker: parse quote volume failed", "symbol", t.InstId, "error", err)
				continue
			}

			select {
			case ch <- TickerUpdate{
				Symbol:      t.InstId,
				QuoteVolume: quoteVol,
			}:
			case <-ctx.Done():
				return
			}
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
	Arg  bitget.Arg      `json:"arg"`
	Data []tickerPayload `json:"data"`
}

type tickerPayload struct {
	InstId      string `json:"instId"`
	QuoteVolume string `json:"quoteVolume"`
}
