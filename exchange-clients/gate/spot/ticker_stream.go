package spot

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"

	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
	"warden/exchange-clients/gate"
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
	conn, err := gate.DialAndSubscribe(ctx, s.baseURL, "spot.tickers", symbols, "spot")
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

		var raw tickerMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("ticker: unmarshal failed", "error", err)
			continue
		}
		if raw.Result == nil {
			continue
		}

		quoteVol, err := strconv.ParseFloat(raw.Result.QuoteVolume, 64)
		if err != nil {
			slog.Warn("ticker: parse quote volume failed", "symbol", raw.Result.CurrencyPair, "error", err)
			continue
		}

		last, err := strconv.ParseFloat(raw.Result.Last, 64)
		if err != nil {
			continue
		}
		change, err := strconv.ParseFloat(raw.Result.ChangePercentage, 64)
		if err != nil {
			continue
		}
		select {
		case ch <- TickerUpdate{
			LastPrice:    last,
			Change24hPct: change,
			Symbol:       raw.Result.CurrencyPair,
			QuoteVolume:  quoteVol,
		}:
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
	Channel string        `json:"channel"`
	Result  *tickerResult `json:"result"`
}

type tickerResult struct {
	CurrencyPair     string `json:"currency_pair"`
	QuoteVolume      string `json:"quote_volume"`
	Last             string `json:"last"`
	ChangePercentage string `json:"change_percentage"`
}
