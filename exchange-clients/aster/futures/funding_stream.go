package futures

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"

	"warden/exchange-clients/aster"
	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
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

func (s *FundingStream) Subscribe(ctx context.Context) (<-chan FundingUpdate, error) {
	conn, err := aster.DialAndSubscribe(ctx, s.baseURL, []string{"!markPrice@arr@1s"})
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
		data, err := aster.ReadMessage(conn)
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
		updates, ok := parseFundingArray(data)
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

func parseFundingArray(data []byte) ([]FundingUpdate, bool) {
	var items []struct {
		Event           string `json:"e"`
		EventTime       int64  `json:"E"`
		MarkPrice       string `json:"p"`
		SettlePrice     string `json:"P"`
		Symbol          string `json:"s"`
		FundingRate     string `json:"r"`
		NextFundingTime int64  `json:"T"`
	}
	if err := json.Unmarshal(data, &items); err != nil {
		slog.Warn("funding: unmarshal failed", "error", err)
		return nil, false
	}
	updates := make([]FundingUpdate, 0, len(items))
	for _, item := range items {
		if item.Event != "markPriceUpdate" || item.Symbol == "" || item.FundingRate == "" {
			continue
		}
		rate, err := strconv.ParseFloat(item.FundingRate, 64)
		if err != nil {
			slog.Warn("funding: parse rate failed", "symbol", item.Symbol, "raw", item.FundingRate, "error", err)
			continue
		}
		updates = append(updates, FundingUpdate{
			Symbol:          item.Symbol,
			Rate:            rate,
			NextFundingTime: item.NextFundingTime,
		})
	}
	return updates, true
}
