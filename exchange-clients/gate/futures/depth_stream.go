package futures

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
	"warden/exchange-clients/gate"
)

type DepthStream struct {
	baseURL    string
	depthLevel int
	mu         sync.Mutex
	conn       *client.WSConn
	errCh      chan error
}

func NewDepthStream(cfg config.MarketConfig, depthLevel int) *DepthStream {
	return &DepthStream{baseURL: cfg.WsBaseURL, depthLevel: depthLevel}
}

func (s *DepthStream) Subscribe(ctx context.Context, symbols []string) (<-chan DepthUpdate, error) {
	payload := make([]string, 0, len(symbols))
	for _, sym := range symbols {
		payload = append(payload, fmt.Sprintf("ob.%s.%d", sym, s.depthLevel))
	}

	conn, err := gate.DialAndSubscribe(ctx, s.baseURL, "futures.obu", payload, "futures")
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

		var raw depthMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("depth: unmarshal failed", "error", err)
			continue
		}
		if raw.Result == nil {
			continue
		}

		symbol := parseSymbolFromStream(raw.Result.S)

		select {
		case ch <- DepthUpdate{
			Symbol:   symbol,
			Full:     raw.Result.Full,
			Bids:     parseLevels(raw.Result.Bids),
			Asks:     parseLevels(raw.Result.Asks),
			UpdateID: raw.Result.U,
			Ts:       raw.Result.T,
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

func parseSymbolFromStream(s string) string {
	parts := strings.Split(s, ".")
	if len(parts) >= 2 {
		return parts[1]
	}
	return s
}

type depthMessage struct {
	Channel string       `json:"channel"`
	Result  *depthResult `json:"result"`
}

type depthResult struct {
	T    int64      `json:"t"`
	Full bool       `json:"full"`
	S    string     `json:"s"`
	U    int64      `json:"u"`
	Bids [][]string `json:"b"`
	Asks [][]string `json:"a"`
}
