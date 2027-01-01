package futures

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"

	"warden/exchange-clients/binance"
	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
)

type FundingStream struct {
	baseURL string
	mu      sync.Mutex
	conn    *client.WSConn
	errCh   chan error
}

func NewFundingStream(cfg config.MarketConfig) *FundingStream {
	return &FundingStream{baseURL: cfg.WsBaseURL}
}

func (s *FundingStream) Subscribe(ctx context.Context) (<-chan FundingUpdate, error) {
	conn, err := binance.DialAndSubscribe(ctx, s.baseURL, []string{"!markPrice@arr@1s"})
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

	ch := make(chan FundingUpdate, 256)
	go s.readLoop(ctx, conn, ch)
	return ch, nil
}

func (s *FundingStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
}

func (s *FundingStream) Conn() *client.WSConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn
}

func (s *FundingStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		err := s.conn.Close()
		s.conn = nil
		return err
	}
	return nil
}

func (s *FundingStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- FundingUpdate) {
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

		var items []json.RawMessage
		if err := json.Unmarshal(data, &items); err != nil {
			continue
		}

		for _, item := range items {
			update, ok := parseFunding(item)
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

func parseFunding(data []byte) (FundingUpdate, bool) {
	var raw struct {
		Symbol          string `json:"s"`
		FundingRate     string `json:"r"`
		NextFundingTime int64  `json:"T"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		slog.Warn("funding: unmarshal item failed", "error", err)
		return FundingUpdate{}, false
	}
	if raw.Symbol == "" || raw.FundingRate == "" {
		return FundingUpdate{}, false
	}
	rate, err := strconv.ParseFloat(raw.FundingRate, 64)
	if err != nil {
		slog.Warn("funding: parse rate failed", "symbol", raw.Symbol, "raw", raw.FundingRate, "error", err)
		return FundingUpdate{}, false
	}
	return FundingUpdate{
		Symbol:          raw.Symbol,
		Rate:            rate,
		NextFundingTime: raw.NextFundingTime,
	}, true
}
