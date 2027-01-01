package futures

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"

	"warden/exchange-clients/binance"
	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
)

type ContractInfoStream struct {
	baseURL string
	mu      sync.Mutex
	conn    *client.WSConn
	errCh   chan error
}

func NewContractInfoStream(cfg config.MarketConfig) *ContractInfoStream {
	return &ContractInfoStream{baseURL: cfg.WsBaseURL}
}

func (s *ContractInfoStream) Subscribe(ctx context.Context) (<-chan ContractInfo, error) {
	conn, err := client.DialWS(ctx, s.baseURL+"/!contractInfo")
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

	ch := make(chan ContractInfo, client.StreamBuffer)
	go s.readLoop(ctx, conn, ch)
	return ch, nil
}

func (s *ContractInfoStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
}

func (s *ContractInfoStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- ContractInfo) {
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
		var raw struct {
			Event     string `json:"e"`
			EventTime int64  `json:"E"`
			Symbols   []struct {
				Symbol       string `json:"s"`
				ContractType string `json:"ct"`
				Status       string `json:"cs"`
			} `json:"s"`
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("contractinfo: unmarshal failed", "error", err)
			continue
		}
		if raw.Event != "contractInfo" {
			continue
		}
		for _, sym := range raw.Symbols {
			select {
			case ch <- ContractInfo{
				Symbol:       sym.Symbol,
				ContractType: sym.ContractType,
				Status:       sym.Status,
			}:
			case <-ctx.Done():
				return
			}
		}
	}
}

func (s *ContractInfoStream) Conn() *client.WSConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn
}

func (s *ContractInfoStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		err := s.conn.Close()
		s.conn = nil
		return err
	}
	return nil
}
