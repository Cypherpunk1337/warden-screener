package futures

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"

	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
	"warden/exchange-clients/kucoin"
)

type FundingUpdate struct {
	Symbol          string
	Rate            float64
	NextFundingTime int64
}

type FundingStream struct {
	wsURL string
	mu    sync.Mutex
	conn  *kucoin.V2Conn
	errCh chan error
}

func NewFundingStream(cfg config.MarketConfig) *FundingStream {
	return &FundingStream{wsURL: cfg.WsBaseURL}
}

func (s *FundingStream) Subscribe(ctx context.Context) (<-chan FundingUpdate, error) {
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

	ch := make(chan FundingUpdate, client.StreamBuffer)
	go s.readLoop(ctx, conn, ch, errCh)
	go func() {
		if err := conn.Send(ctx, kucoin.V2Request{Action: "SUBSCRIBE", Channel: "funding-fee-all-symbols"}); err != nil && ctx.Err() == nil {
			slog.Warn("kucoin funding: subscribe failed, closing connection", "error", err)
			conn.Close()
		}
	}()
	return ch, nil
}

func (s *FundingStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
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

func (s *FundingStream) readLoop(ctx context.Context, conn *kucoin.V2Conn, ch chan<- FundingUpdate, errCh chan<- error) {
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
		for _, update := range ParseFundingRates(data) {
			select {
			case ch <- update:
			case <-ctx.Done():
				return
			}
		}
	}
}

func ParseFundingRates(data []byte) []FundingUpdate {
	var msg struct {
		Type string `json:"T"`
		Data []struct {
			Symbol      string `json:"s"`
			Rate        string `json:"fr"`
			NextTime    int64  `json:"nt"`
			Granularity int64  `json:"gl"`
		} `json:"d"`
	}
	if err := json.Unmarshal(data, &msg); err != nil {
		slog.Warn("kucoin funding: unmarshal failed", "error", err)
		return nil
	}
	if msg.Type != "funding-fee-all-symbols" {
		return nil
	}
	updates := make([]FundingUpdate, 0, len(msg.Data))
	for _, d := range msg.Data {
		rate, err := strconv.ParseFloat(d.Rate, 64)
		if err != nil || d.NextTime <= 0 {
			continue
		}
		updates = append(updates, FundingUpdate{Symbol: d.Symbol, Rate: rate, NextFundingTime: d.NextTime})
	}
	return updates
}
