package futures

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
	"warden/exchange-clients/kucoin"
)

type DepthStream struct {
	baseURL    string
	httpClient *http.Client
	mu         sync.Mutex
	conn       *client.WSConn
	errCh      chan error
}

func NewDepthStream(cfg config.MarketConfig, httpClient *http.Client) *DepthStream {
	return &DepthStream{
		baseURL:    cfg.BaseURL,
		httpClient: httpClient,
	}
}

func (s *DepthStream) Subscribe(ctx context.Context, symbols []string) (<-chan DepthUpdate, error) {
	token, err := kucoin.GetPublicToken(ctx, s.httpClient, s.baseURL)
	if err != nil {
		return nil, err
	}

	topics := make([]string, 0, len(symbols))
	for _, sym := range symbols {
		topics = append(topics, "/contractMarket/level2:"+sym)
	}

	conn, err := kucoin.DialAndSubscribe(ctx, token.Endpoint, token.Token, topics)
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

func (s *DepthStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- DepthUpdate) {
	defer close(ch)
	for {
		data, err := kucoin.ReadMessage(conn)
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

		var msg depthMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			slog.Warn("depth: unmarshal failed", "error", err)
			continue
		}

		parts := strings.SplitN(msg.Data.Change, ",", 3)
		if len(parts) < 3 {
			continue
		}

		price, err := strconv.ParseFloat(parts[0], 64)
		if err != nil {
			continue
		}
		qty, err := strconv.ParseFloat(parts[2], 64)
		if err != nil {
			continue
		}

		symbol := parseSymbolFromTopic(msg.Topic)

		update := DepthUpdate{
			Symbol:    symbol,
			Sequence:  msg.Data.Sequence,
			Timestamp: msg.Data.Timestamp,
		}

		if parts[1] == "buy" {
			update.Bids = []Level{{Price: price, Qty: qty}}
		} else {
			update.Asks = []Level{{Price: price, Qty: qty}}
		}

		select {
		case ch <- update:
		case <-ctx.Done():
			return
		}
	}
}

func parseSymbolFromTopic(topic string) string {
	if idx := strings.LastIndex(topic, ":"); idx >= 0 {
		return topic[idx+1:]
	}
	return topic
}

type depthMessage struct {
	Topic string           `json:"topic"`
	Data  depthMessageData `json:"data"`
}

type depthMessageData struct {
	Sequence  int64  `json:"sequence"`
	Change    string `json:"change"`
	Timestamp int64  `json:"timestamp"`
}
