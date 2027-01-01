package spot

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

type DepthStream struct {
	baseURL string
	mu      sync.Mutex
	conn    *client.WSConn
	errCh   chan error
}

func NewDepthStream(cfg config.MarketConfig) *DepthStream {
	return &DepthStream{baseURL: cfg.WsBaseURL}
}

func (s *DepthStream) Subscribe(ctx context.Context, symbols []string) (<-chan DepthUpdate, error) {
	args := make([]bitget.Arg, 0, len(symbols))
	for _, sym := range symbols {
		args = append(args, bitget.Arg{
			InstType: "SPOT",
			Channel:  "books",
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

	ch := make(chan DepthUpdate, client.StreamBuffer)
	go s.readLoop(ctx, conn, ch)
	return ch, nil
}

func (s *DepthStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
}

func (s *DepthStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- DepthUpdate) {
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

		var raw depthMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("depth: unmarshal failed", "error", err)
			continue
		}
		if raw.Action == "" || len(raw.Data) == 0 {
			continue
		}

		d := raw.Data[0]
		ts, _ := strconv.ParseInt(d.Ts, 10, 64)
		var checksum int32
		if d.Checksum != nil {
			checksum = int32(*d.Checksum)
		}

		select {
		case ch <- DepthUpdate{
			Symbol:   raw.Arg.InstId,
			Action:   raw.Action,
			Bids:     parseLevels(d.Bids),
			Asks:     parseLevels(d.Asks),
			RawBids:  d.Bids,
			RawAsks:  d.Asks,
			Seq:      d.Seq,
			PSeq:     d.PSeq,
			Checksum: checksum,
			Ts:       ts,
		}:
		case <-ctx.Done():
			return
		}
	}
}

func (s *DepthStream) Conn() *client.WSConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn
}

func (s *DepthStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		err := s.conn.Close()
		s.conn = nil
		return err
	}
	return nil
}

type depthMessage struct {
	Action string    `json:"action"`
	Arg    bitget.Arg `json:"arg"`
	Data   []depthPayload `json:"data"`
}

type depthPayload struct {
	Asks     [][]string `json:"asks"`
	Bids     [][]string `json:"bids"`
	Checksum *int64     `json:"checksum"`
	Seq      string     `json:"seq"`
	PSeq     string     `json:"prevSeqId"`
	Ts       string     `json:"ts"`
}
