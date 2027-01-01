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

type FundingStream struct {
	baseURL string
	mu      sync.Mutex
	conn    *client.WSConn
	errCh   chan error
	state   map[string]FundingUpdate
}

func NewFundingStream(cfg config.MarketConfig) *FundingStream {
	return &FundingStream{
		baseURL: cfg.WsBaseURL,
		state:   make(map[string]FundingUpdate),
	}
}

func (s *FundingStream) Subscribe(ctx context.Context, symbols []string) (<-chan FundingUpdate, error) {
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
	s.state = make(map[string]FundingUpdate)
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

		var raw fundingTickerMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("funding: unmarshal failed", "error", err)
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

		update, ok := s.merge(raw.Type, symbol, raw.Data)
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

func (s *FundingStream) merge(msgType, symbol string, data fundingTickerData) (FundingUpdate, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	current, exists := s.state[symbol]
	current.Symbol = symbol

	if data.FundingRate != "" {
		v, err := strconv.ParseFloat(data.FundingRate, 64)
		if err != nil {
			slog.Warn("funding: parse rate failed", "symbol", symbol, "raw", data.FundingRate, "error", err)
			return FundingUpdate{}, false
		}
		current.Rate = v
	}

	if data.NextFundingTime != "" {
		v, err := strconv.ParseInt(data.NextFundingTime, 10, 64)
		if err != nil {
			slog.Warn("funding: parse nextFundingTime failed", "symbol", symbol, "raw", data.NextFundingTime, "error", err)
			return FundingUpdate{}, false
		}
		current.NextFundingTime = v
	}

	s.state[symbol] = current

	if msgType == "snapshot" {
		if current.NextFundingTime == 0 {
			return FundingUpdate{}, false
		}
		return current, true
	}

	if !exists || (data.FundingRate == "" && data.NextFundingTime == "") {
		return FundingUpdate{}, false
	}
	if current.NextFundingTime == 0 {
		return FundingUpdate{}, false
	}
	return current, true
}

type fundingTickerMessage struct {
	Topic string            `json:"topic"`
	Type  string            `json:"type"`
	Data  fundingTickerData `json:"data"`
}

type fundingTickerData struct {
	FundingRate     string `json:"fundingRate"`
	NextFundingTime string `json:"nextFundingTime"`
}
