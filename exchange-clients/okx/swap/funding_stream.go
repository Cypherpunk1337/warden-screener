package swap

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"

	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
	"warden/exchange-clients/okx"
)

type FundingStream struct {
	wsURL string
	mu    sync.Mutex
	conn  *client.WSConn
	errCh chan error
}

func NewFundingStream(cfg config.MarketConfig) *FundingStream {
	return &FundingStream{wsURL: cfg.WsBaseURL}
}

func (s *FundingStream) Subscribe(ctx context.Context, symbols []string) (<-chan FundingUpdate, error) {
	args := make([]okx.SubArg, 0, len(symbols))
	for _, sym := range symbols {
		args = append(args, okx.SubArg{Channel: "funding-rate", InstId: sym})
	}

	conn, err := okx.DialAndSubscribe(ctx, s.wsURL, args)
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
		data, err := okx.ReadMessage(conn)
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

		var raw fundingMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("okx funding: unmarshal failed", "error", err)
			continue
		}
		if raw.Arg.Channel != "funding-rate" || len(raw.Data) == 0 {
			continue
		}

		for _, item := range raw.Data {
			update, ok := parseOkxFunding(item)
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

func parseOkxFunding(d fundingData) (FundingUpdate, bool) {
	if d.InstId == "" || d.FundingRate == "" || d.FundingTime == "" {
		return FundingUpdate{}, false
	}
	rate, err := strconv.ParseFloat(d.FundingRate, 64)
	if err != nil {
		slog.Warn("okx funding: parse rate failed", "instId", d.InstId, "raw", d.FundingRate, "error", err)
		return FundingUpdate{}, false
	}
	next, err := strconv.ParseInt(d.FundingTime, 10, 64)
	if err != nil {
		slog.Warn("okx funding: parse fundingTime failed", "instId", d.InstId, "raw", d.FundingTime, "error", err)
		return FundingUpdate{}, false
	}
	return FundingUpdate{
		Symbol:          d.InstId,
		Rate:            rate,
		NextFundingTime: next,
	}, true
}

type fundingMessage struct {
	Arg  fundingArg    `json:"arg"`
	Data []fundingData `json:"data"`
}

type fundingArg struct {
	Channel string `json:"channel"`
	InstId  string `json:"instId"`
}

type fundingData struct {
	InstId      string `json:"instId"`
	FundingRate string `json:"fundingRate"`
	FundingTime string `json:"fundingTime"`
}
