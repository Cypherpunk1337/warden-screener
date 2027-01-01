package spot

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"warden/exchange-clients/binance"
	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
)

type flexFloat float64

func (f *flexFloat) UnmarshalJSON(data []byte) error {
	var n float64
	if err := json.Unmarshal(data, &n); err == nil {
		*f = flexFloat(n)
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return err
	}
	*f = flexFloat(v)
	return nil
}

type AllTickerStream struct {
	baseURL string
	mu      sync.Mutex
	conn    *client.WSConn
	errCh   chan error
}

func NewAllTickerStream(cfg config.MarketConfig) *AllTickerStream {
	return &AllTickerStream{baseURL: cfg.WsBaseURL}
}

func (s *AllTickerStream) Subscribe(ctx context.Context, symbols []string) (<-chan TickerUpdate, error) {
	params := make([]string, 0, len(symbols))
	for _, symbol := range symbols {
		params = append(params, strings.ToLower(symbol)+"@ticker")
	}
	conn, err := client.DialWS(ctx, s.baseURL)
	if err != nil {
		return nil, err
	}
	for start := 0; start < len(params); start += 100 {
		if start > 0 {
			select {
			case <-ctx.Done():
				conn.Close()
				return nil, ctx.Err()
			case <-time.After(300 * time.Millisecond):
			}
		}
		if err := binance.Subscribe(conn, params[start:min(start+100, len(params))]); err != nil {
			conn.Close()
			return nil, err
		}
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

func (s *AllTickerStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
}

func (s *AllTickerStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- TickerUpdate) {
	defer close(ch)
	for {
		data, err := binance.ReadMessage(conn)
		if err != nil {
			select {
			case s.errCh <- err:
			default:
			}
			return
		}

		items := []json.RawMessage{data}

		for _, item := range items {
			update, ok := parseTicker(item)
			if !ok {
				continue
			}
			select {
			case ch <- update:
			case <-ctx.Done():
				return
			}
		}
	}
}

func parseTicker(data []byte) (TickerUpdate, bool) {
	var raw struct {
		Symbol             string    `json:"s"`
		PriceChange        flexFloat `json:"p"`
		PriceChangePercent flexFloat `json:"P"`
		LastPrice          flexFloat `json:"c"`
		QuoteVolume        flexFloat `json:"q"`
		TradeCount24h      int64     `json:"n"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		slog.Warn("all_ticker: unmarshal item failed", "error", err)
		return TickerUpdate{}, false
	}
	if raw.Symbol == "" {
		return TickerUpdate{}, false
	}
	return TickerUpdate{
		Symbol:             raw.Symbol,
		PriceChange:        float64(raw.PriceChange),
		PriceChangePercent: float64(raw.PriceChangePercent),
		LastPrice:          float64(raw.LastPrice),
		QuoteVolume:        float64(raw.QuoteVolume),
		TradeCount24h:      raw.TradeCount24h,
	}, true
}

func (s *AllTickerStream) Conn() *client.WSConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn
}

func (s *AllTickerStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		err := s.conn.Close()
		s.conn = nil
		return err
	}
	return nil
}
