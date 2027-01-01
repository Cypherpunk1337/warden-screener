package futures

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

type FundingUpdate struct {
	Symbol          string
	Rate            float64
	NextFundingTime int64
}

type FundingStream struct {
	baseURL string
	mu      sync.Mutex
	conn    *client.WSConn
	errCh   chan error
}

func NewFundingStream(cfg config.MarketConfig) *FundingStream {
	return &FundingStream{baseURL: cfg.WsBaseURL}
}

func (s *FundingStream) Subscribe(ctx context.Context, symbols []string) (<-chan FundingUpdate, error) {
	conn, err := gate.DialAndSubscribe(ctx, s.baseURL, "futures.tickers", symbols, "futures")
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

	ch := make(chan FundingUpdate, client.StreamBuffer)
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
		updates, ok := parseFundingMessage(data)
		if !ok {
			continue
		}
		for _, update := range updates {
			select {
			case ch <- update:
			case <-ctx.Done():
				return
			}
		}
	}
}

func parseFundingMessage(data []byte) ([]FundingUpdate, bool) {
	var raw struct {
		Channel string `json:"channel"`
		Event   string `json:"event"`
		Result  []struct {
			Contract         string `json:"contract"`
			FundingRate      string `json:"funding_rate"`
			FundingNextApply int64  `json:"funding_next_apply"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		slog.Warn("funding: unmarshal failed", "error", err)
		return nil, false
	}
	if raw.Channel != "futures.tickers" || raw.Event != "update" {
		return nil, false
	}
	updates := make([]FundingUpdate, 0, len(raw.Result))
	for _, r := range raw.Result {
		if r.Contract == "" || r.FundingRate == "" || r.FundingNextApply <= 0 {
			continue
		}
		rate, err := strconv.ParseFloat(r.FundingRate, 64)
		if err != nil {
			slog.Warn("funding: parse rate failed", "contract", r.Contract, "raw", r.FundingRate, "error", err)
			continue
		}
		updates = append(updates, FundingUpdate{
			Symbol:          r.Contract,
			Rate:            rate,
			NextFundingTime: r.FundingNextApply * 1000,
		})
	}
	return updates, true
}
