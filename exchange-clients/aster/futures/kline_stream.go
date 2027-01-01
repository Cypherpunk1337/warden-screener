package futures

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"

	"warden/exchange-clients/aster"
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

var closedMarker = []byte(`"x":true`)

func (s *KlineStream) Subscribe(ctx context.Context, symbols []string, interval string) (<-chan KlineUpdate, error) {
	params := make([]string, 0, len(symbols))
	for _, sym := range symbols {
		params = append(params, fmt.Sprintf("%s@kline_%s", sym, interval))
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
		data, err := aster.ReadMessage(conn)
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
		update, ok := parseKlineEvent(data)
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

func parseKlineEvent(data []byte) (KlineUpdate, bool) {
	var raw struct {
		Event     string `json:"e"`
		EventTime int64  `json:"E"`
		Symbol    string `json:"s"`
		K         struct {
			Interval      string          `json:"i"`
			OpenTime      int64           `json:"t"`
			CloseTime     int64           `json:"T"`
			Open          json.RawMessage `json:"o"`
			High          json.RawMessage `json:"h"`
			Low           json.RawMessage `json:"l"`
			Close         json.RawMessage `json:"c"`
			Volume        json.RawMessage `json:"v"`
			QuoteVolume   json.RawMessage `json:"q"`
			TradeCount    int64           `json:"n"`
			TakerBuyQuote json.RawMessage `json:"Q"`
			IsClosed      bool            `json:"x"`
			LastTradeID   int64           `json:"L"`
			TakerBuyBase  json.RawMessage `json:"V"`
		} `json:"k"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		slog.Warn("kline: unmarshal failed", "error", err)
		return KlineUpdate{}, false
	}
	if raw.Event != "kline" {
		return KlineUpdate{}, false
	}
	k := Kline{
		OpenTime:   raw.K.OpenTime,
		CloseTime:  raw.K.CloseTime,
		TradeCount: raw.K.TradeCount,
	}
	fields := []struct {
		name string
		raw  json.RawMessage
		dst  *float64
	}{
		{"open", raw.K.Open, &k.Open},
		{"high", raw.K.High, &k.High},
		{"low", raw.K.Low, &k.Low},
		{"close", raw.K.Close, &k.Close},
		{"volume", raw.K.Volume, &k.Volume},
		{"quote volume", raw.K.QuoteVolume, &k.QuoteVolume},
	}
	for _, f := range fields {
		v, err := parseFlexFloat(f.raw)
		if err != nil {
			slog.Warn("kline: parse "+f.name+" failed", "symbol", raw.Symbol, "error", err)
			return KlineUpdate{}, false
		}
		*f.dst = v
	}
	k.TakerBuyQuoteVolume, _ = parseFlexFloat(raw.K.TakerBuyQuote)
	return KlineUpdate{
		Symbol:   raw.Symbol,
		Interval: raw.K.Interval,
		Kline:    k,
		IsClosed: raw.K.IsClosed,
	}, true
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
