package futures

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"warden/exchange-clients/aster"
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
	params := make([]string, 0, len(symbols))
	for _, sym := range symbols {
		params = append(params, fmt.Sprintf("%s@depth@100ms", sym))
	}

	conn, err := aster.DialAndSubscribe(ctx, s.baseURL, params)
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
		var raw struct {
			Event       string     `json:"e"`
			EventTime   int64      `json:"E"`
			Symbol      string     `json:"s"`
			TxTime      int64      `json:"T"`
			FirstID     int64      `json:"U"`
			FinalID     int64      `json:"u"`
			PrevFinalID int64      `json:"pu"`
			Bids        [][]string `json:"b"`
			Asks        [][]string `json:"a"`
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("depth: unmarshal failed", "error", err)
			continue
		}
		if raw.Event != "depthUpdate" {
			continue
		}
		select {
		case ch <- DepthUpdate{
			Symbol:      raw.Symbol,
			Bids:        parseLevels(raw.Bids),
			Asks:        parseLevels(raw.Asks),
			Timestamp:   time.UnixMilli(raw.TxTime),
			FirstID:     raw.FirstID,
			FinalID:     raw.FinalID,
			PrevFinalID: raw.PrevFinalID,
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
