package spot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"sync"

	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
	"warden/exchange-clients/okx"
)

type KlineStream struct {
	wsURL      string
	closedOnly bool
	mu         sync.Mutex
	conn       *client.WSConn
	errCh      chan error
}

func NewKlineStream(cfg config.MarketConfig) *KlineStream {
	return &KlineStream{wsURL: cfg.WsBaseURL}
}

func NewClosedKlineStream(cfg config.MarketConfig) *KlineStream {
	return &KlineStream{wsURL: cfg.WsBaseURL, closedOnly: true}
}

var closedMarker = []byte(`"1"]`)

func (s *KlineStream) Subscribe(ctx context.Context, symbols []string, interval string) (<-chan KlineUpdate, error) {
	intervalMs := intervalToMs(interval)
	channel := intervalToChannel(interval)
	if intervalMs == 0 || channel == "" {
		return nil, fmt.Errorf("unsupported interval: %s", interval)
	}

	args := make([]okx.SubArg, 0, len(symbols))
	for _, sym := range symbols {
		args = append(args, okx.SubArg{Channel: channel, InstId: sym})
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

	ch := make(chan KlineUpdate, client.StreamBuffer)
	go s.readLoop(ctx, conn, ch, interval, intervalMs)
	return ch, nil
}

func (s *KlineStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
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

func (s *KlineStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- KlineUpdate, interval string, intervalMs int64) {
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
		if s.closedOnly && !bytes.Contains(data, closedMarker) {
			continue
		}
		if data == nil {
			continue
		}

		var raw klineMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("okx kline: unmarshal failed", "error", err)
			continue
		}
		if raw.Arg.Channel == "" || len(raw.Data) == 0 {
			continue
		}

		for _, row := range raw.Data {
			k, err := parseKlineRow(row, intervalMs)
			if err != nil {
				slog.Warn("okx kline: parse row failed", "instId", raw.Arg.InstId, "error", err)
				continue
			}
			isClosed := len(row) >= 9 && row[8] == "1"
			if s.closedOnly && !isClosed {
				continue
			}

			select {
			case ch <- KlineUpdate{
				Symbol:   raw.Arg.InstId,
				Interval: interval,
				Kline:    k,
				IsClosed: isClosed,
			}:
			case <-ctx.Done():
				return
			}
		}
	}
}

func parseKlineRow(row []string, intervalMs int64) (Kline, error) {
	if len(row) < 8 {
		return Kline{}, fmt.Errorf("kline row too short: %d", len(row))
	}
	openTime, err := strconv.ParseInt(row[0], 10, 64)
	if err != nil {
		return Kline{}, fmt.Errorf("parse ts: %w", err)
	}
	open, err := strconv.ParseFloat(row[1], 64)
	if err != nil {
		return Kline{}, fmt.Errorf("parse open: %w", err)
	}
	high, err := strconv.ParseFloat(row[2], 64)
	if err != nil {
		return Kline{}, fmt.Errorf("parse high: %w", err)
	}
	low, err := strconv.ParseFloat(row[3], 64)
	if err != nil {
		return Kline{}, fmt.Errorf("parse low: %w", err)
	}
	cl, err := strconv.ParseFloat(row[4], 64)
	if err != nil {
		return Kline{}, fmt.Errorf("parse close: %w", err)
	}
	volBase, err := strconv.ParseFloat(row[5], 64)
	if err != nil {
		return Kline{}, fmt.Errorf("parse volCcy: %w", err)
	}
	quoteVol, err := strconv.ParseFloat(row[7], 64)
	if err != nil {
		return Kline{}, fmt.Errorf("parse volCcyQuote: %w", err)
	}

	return Kline{
		OpenTime:    openTime,
		Open:        open,
		High:        high,
		Low:         low,
		Close:       cl,
		Volume:      volBase,
		QuoteVolume: quoteVol,
		CloseTime:   openTime + intervalMs - 1,
	}, nil
}

func intervalToChannel(interval string) string {
	switch interval {
	case "1m":
		return "candle1m"
	case "5m":
		return "candle5m"
	case "1h":
		return "candle1H"
	}
	return ""
}

func intervalToMs(interval string) int64 {
	switch interval {
	case "1m":
		return 60_000
	case "5m":
		return 300_000
	case "1h":
		return 3_600_000
	}
	return 0
}

type klineMessage struct {
	Arg  klineArg   `json:"arg"`
	Data [][]string `json:"data"`
}

type klineArg struct {
	Channel string `json:"channel"`
	InstId  string `json:"instId"`
}
