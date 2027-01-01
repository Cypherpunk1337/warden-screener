package spot

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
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
		topics = append(topics, "/market/level2:"+sym)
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

		update := DepthUpdate{
			Symbol:        msg.Data.Symbol,
			SequenceStart: msg.Data.SequenceStart,
			SequenceEnd:   msg.Data.SequenceEnd,
		}

		for _, entry := range msg.Data.Changes.Asks {
			if len(entry) < 2 {
				continue
			}
			price, err := strconv.ParseFloat(entry[0], 64)
			if err != nil {
				continue
			}
			qty, err := strconv.ParseFloat(entry[1], 64)
			if err != nil {
				continue
			}
			update.Asks = append(update.Asks, Level{Price: price, Qty: qty})
		}

		for _, entry := range msg.Data.Changes.Bids {
			if len(entry) < 2 {
				continue
			}
			price, err := strconv.ParseFloat(entry[0], 64)
			if err != nil {
				continue
			}
			qty, err := strconv.ParseFloat(entry[1], 64)
			if err != nil {
				continue
			}
			update.Bids = append(update.Bids, Level{Price: price, Qty: qty})
		}

		select {
		case ch <- update:
		case <-ctx.Done():
			return
		}
	}
}

type depthMessage struct {
	Data depthMessageData `json:"data"`
}

type depthMessageData struct {
	SequenceStart int64        `json:"sequenceStart"`
	SequenceEnd   int64        `json:"sequenceEnd"`
	Symbol        string       `json:"symbol"`
	Changes       depthChanges `json:"changes"`
}

type depthChanges struct {
	Asks [][]string `json:"asks"`
	Bids [][]string `json:"bids"`
}
