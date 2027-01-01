package futures

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"warden/exchange-clients/binance"
	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
)

type AggTradeStream struct {
	baseURL string
	mu      sync.Mutex
	conn    *client.WSConn
	errCh   chan error
}

func NewAggTradeStream(cfg config.MarketConfig) *AggTradeStream {
	return &AggTradeStream{baseURL: cfg.WsBaseURL}
}

func (s *AggTradeStream) Subscribe(ctx context.Context, symbols []string) (<-chan AggTrade, error) {
	params := make([]string, 0, len(symbols))
	for _, sym := range symbols {
		params = append(params, fmt.Sprintf("%s@aggTrade", sym))
	}

	conn, err := binance.DialAndSubscribe(ctx, s.baseURL, params)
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

	ch := make(chan AggTrade, client.StreamBuffer)
	go s.readLoop(ctx, conn, ch)
	return ch, nil
}

func (s *AggTradeStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
}

func (s *AggTradeStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- AggTrade) {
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
			Event      string `json:"e"`
			EventTime  int64  `json:"E"`
			Symbol     string `json:"s"`
			Price      string `json:"p"`
			Qty        string `json:"q"`
			NominalQty string `json:"nq"`
			Timestamp  int64  `json:"T"`
			IsBuyer    bool   `json:"m"`
			FirstID    int64  `json:"f"`
			LastID     int64  `json:"l"`
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("aggtrade: unmarshal failed", "error", err)
			continue
		}
		if raw.Event != "aggTrade" {
			continue
		}
		price, err := strconv.ParseFloat(raw.Price, 64)
		if err != nil {
			slog.Warn("aggtrade: parse price failed", "symbol", raw.Symbol, "raw", raw.Price, "error", err)
			continue
		}
		qty, err := strconv.ParseFloat(raw.Qty, 64)
		if err != nil {
			slog.Warn("aggtrade: parse qty failed", "symbol", raw.Symbol, "raw", raw.Qty, "error", err)
			continue
		}
		nq, err := strconv.ParseFloat(raw.NominalQty, 64)
		if err != nil {
			slog.Warn("aggtrade: parse nominal qty failed", "symbol", raw.Symbol, "raw", raw.NominalQty, "error", err)
			continue
		}
		select {
		case ch <- AggTrade{
			Symbol:       raw.Symbol,
			Price:        price,
			Qty:          qty,
			NominalQty:   nq,
			Timestamp:    time.UnixMilli(raw.Timestamp),
			IsBuyer:      raw.IsBuyer,
			FirstTradeID: raw.FirstID,
			LastTradeID:  raw.LastID,
		}:
		case <-ctx.Done():
			return
		}
	}
}

func (s *AggTradeStream) Conn() *client.WSConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn
}

func (s *AggTradeStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		err := s.conn.Close()
		s.conn = nil
		return err
	}
	return nil
}
