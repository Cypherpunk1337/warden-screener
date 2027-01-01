package linear

import (
	"bytes"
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

type KlineStream struct {
	baseURL    string
	closedOnly bool
	mu         sync.Mutex
	conn       *client.WSConn
	errCh      chan error
}

func NewKlineStream(cfg config.MarketConfig) *KlineStream {
	return &KlineStream{baseURL: cfg.WsBaseURL}
}

func NewClosedKlineStream(cfg config.MarketConfig) *KlineStream {
	return &KlineStream{baseURL: cfg.WsBaseURL, closedOnly: true}
}

var closedMarker = []byte(`"confirm":true`)

func (s *KlineStream) Subscribe(ctx context.Context, symbols []string, interval string) (<-chan KlineUpdate, error) {
	args := make([]string, 0, len(symbols))
	for _, sym := range symbols {
		args = append(args, fmt.Sprintf("kline.%s.%s", interval, sym))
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
	s.mu.Unlock()

	ch := make(chan KlineUpdate, client.StreamBuffer)
	go s.readLoop(ctx, conn, ch)
	return ch, nil
}

func (s *KlineStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
}

func (s *KlineStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- KlineUpdate) {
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
		if s.closedOnly && !bytes.Contains(data, closedMarker) {
			continue
		}
		if data == nil {
			continue
		}

		var raw klineMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("kline: unmarshal failed", "error", err)
			continue
		}
		if raw.Topic == "" || len(raw.Data) == 0 {
			continue
		}

		parts := strings.SplitN(raw.Topic, ".", 3)
		if len(parts) < 3 {
			continue
		}
		interval := canonicalInterval(parts[1])
		if interval == "" {
			continue
		}
		symbol := parts[2]

		for _, k := range raw.Data {
			if s.closedOnly && !k.Confirm {
				continue
			}
			open, err := strconv.ParseFloat(k.Open, 64)
			if err != nil {
				slog.Warn("kline: parse open failed", "symbol", symbol, "error", err)
				continue
			}
			high, err := strconv.ParseFloat(k.High, 64)
			if err != nil {
				slog.Warn("kline: parse high failed", "symbol", symbol, "error", err)
				continue
			}
			low, err := strconv.ParseFloat(k.Low, 64)
			if err != nil {
				slog.Warn("kline: parse low failed", "symbol", symbol, "error", err)
				continue
			}
			cl, err := strconv.ParseFloat(k.Close, 64)
			if err != nil {
				slog.Warn("kline: parse close failed", "symbol", symbol, "error", err)
				continue
			}
			vol, err := strconv.ParseFloat(k.Volume, 64)
			if err != nil {
				slog.Warn("kline: parse volume failed", "symbol", symbol, "error", err)
				continue
			}
			quoteVol, err := strconv.ParseFloat(k.Turnover, 64)
			if err != nil {
				slog.Warn("kline: parse turnover failed", "symbol", symbol, "error", err)
				continue
			}

			select {
			case ch <- KlineUpdate{
				Symbol:   symbol,
				Interval: interval,
				Kline: Kline{
					OpenTime:    k.Start,
					Open:        open,
					High:        high,
					Low:         low,
					Close:       cl,
					Volume:      vol,
					QuoteVolume: quoteVol,
					CloseTime:   k.End,
				},
				IsClosed: k.Confirm,
			}:
			case <-ctx.Done():
				return
			}
		}
	}
}

func (s *KlineStream) Conn() *client.WSConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn
}

func (s *KlineStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		err := s.conn.Close()
		s.conn = nil
		return err
	}
	return nil
}

func canonicalInterval(bybitInterval string) string {
	switch bybitInterval {
	case "1":
		return "1m"
	case "3":
		return "3m"
	case "5":
		return "5m"
	case "15":
		return "15m"
	case "30":
		return "30m"
	case "60":
		return "1h"
	case "120":
		return "2h"
	case "240":
		return "4h"
	case "360":
		return "6h"
	case "720":
		return "12h"
	case "D":
		return "1d"
	case "W":
		return "1w"
	case "M":
		return "1M"
	}
	return ""
}

type klineMessage struct {
	Topic string      `json:"topic"`
	Type  string      `json:"type"`
	Ts    int64       `json:"ts"`
	Data  []klineData `json:"data"`
}

type klineData struct {
	Start    int64  `json:"start"`
	End      int64  `json:"end"`
	Open     string `json:"open"`
	High     string `json:"high"`
	Low      string `json:"low"`
	Close    string `json:"close"`
	Volume   string `json:"volume"`
	Turnover string `json:"turnover"`
	Confirm  bool   `json:"confirm"`
}
