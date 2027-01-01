package futures

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"sync"

	"warden/exchange-clients/binance"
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
		data, err := binance.ReadMessage(conn)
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
			} `json:"k"`
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("kline: unmarshal failed", "error", err)
			continue
		}
		if raw.Event != "kline" {
			continue
		}
		open, err := parseFlexFloat(raw.K.Open)
		if err != nil {
			slog.Warn("kline: parse open failed", "symbol", raw.Symbol, "error", err)
			continue
		}
		high, err := parseFlexFloat(raw.K.High)
		if err != nil {
			slog.Warn("kline: parse high failed", "symbol", raw.Symbol, "error", err)
			continue
		}
		low, err := parseFlexFloat(raw.K.Low)
		if err != nil {
			slog.Warn("kline: parse low failed", "symbol", raw.Symbol, "error", err)
			continue
		}
		cl, err := parseFlexFloat(raw.K.Close)
		if err != nil {
			slog.Warn("kline: parse close failed", "symbol", raw.Symbol, "error", err)
			continue
		}
		vol, err := parseFlexFloat(raw.K.Volume)
		if err != nil {
			slog.Warn("kline: parse volume failed", "symbol", raw.Symbol, "error", err)
			continue
		}
		quoteVol, err := parseFlexFloat(raw.K.QuoteVolume)
		if err != nil {
			slog.Warn("kline: parse quote volume failed", "symbol", raw.Symbol, "error", err)
			continue
		}
		takerBuyQuote, err := parseFlexFloat(raw.K.TakerBuyQuote)
		if err != nil {
			takerBuyQuote = 0
		}

		select {
		case ch <- KlineUpdate{
			Symbol:   raw.Symbol,
			Interval: raw.K.Interval,
			Kline: Kline{
				OpenTime:            raw.K.OpenTime,
				Open:                open,
				High:                high,
				Low:                 low,
				Close:               cl,
				Volume:              vol,
				QuoteVolume:         quoteVol,
				CloseTime:           raw.K.CloseTime,
				TradeCount:          raw.K.TradeCount,
				TakerBuyQuoteVolume: takerBuyQuote,
			},
			IsClosed: raw.K.IsClosed,
		}:
		case <-ctx.Done():
			return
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

func parseFlexFloat(raw json.RawMessage) (float64, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strconv.ParseFloat(s, 64)
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err != nil {
		return 0, err
	}
	return f, nil
}
