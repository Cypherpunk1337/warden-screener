package futures

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"sync"

	"warden/exchange-clients/aster"
	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
)

type TickerStream struct {
	baseURL string
	mu      sync.Mutex
	conn    *client.WSConn
	errCh   chan error
}

func NewTickerStream(cfg config.MarketConfig) *TickerStream {
	return &TickerStream{baseURL: cfg.WsBaseURL}
}

func (s *TickerStream) Subscribe(ctx context.Context, symbols []string) (<-chan TickerUpdate, error) {
	params := make([]string, 0, len(symbols))
	for _, sym := range symbols {
		params = append(params, fmt.Sprintf("%s@ticker", sym))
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

	ch := make(chan TickerUpdate, client.StreamBuffer)
	go s.readLoop(ctx, conn, ch)
	return ch, nil
}

func (s *TickerStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
}

func (s *TickerStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- TickerUpdate) {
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
			Event              string `json:"e"`
			EventTime          int64  `json:"E"`
			Symbol             string `json:"s"`
			PriceChange        string `json:"p"`
			PriceChangePercent string `json:"P"`
			LastPrice          string `json:"c"`
			QuoteVolume        string `json:"q"`
			LastQty            string `json:"Q"`
			CloseTime          int64  `json:"C"`
			OpenTime           int64  `json:"O"`
			OpenPrice          string `json:"o"`
			HighPrice          string `json:"h"`
			LowPrice           string `json:"l"`
			Volume             string `json:"v"`
			WeightedAvgPrice   string `json:"w"`
			TradeCount         int64  `json:"n"`
			FirstTradeID       int64  `json:"F"`
			LastTradeID        int64  `json:"L"`
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("ticker: unmarshal failed", "error", err)
			continue
		}
		if raw.Event != "24hrTicker" {
			continue
		}
		priceChange, err := strconv.ParseFloat(raw.PriceChange, 64)
		if err != nil {
			slog.Warn("ticker: parse price change failed", "symbol", raw.Symbol, "error", err)
			continue
		}
		pricePct, err := strconv.ParseFloat(raw.PriceChangePercent, 64)
		if err != nil {
			slog.Warn("ticker: parse price change pct failed", "symbol", raw.Symbol, "error", err)
			continue
		}
		lastPrice, err := strconv.ParseFloat(raw.LastPrice, 64)
		if err != nil {
			slog.Warn("ticker: parse last price failed", "symbol", raw.Symbol, "error", err)
			continue
		}
		quoteVol, err := strconv.ParseFloat(raw.QuoteVolume, 64)
		if err != nil {
			slog.Warn("ticker: parse quote volume failed", "symbol", raw.Symbol, "error", err)
			continue
		}
		select {
		case ch <- TickerUpdate{
			Symbol:             raw.Symbol,
			PriceChange:        priceChange,
			PriceChangePercent: pricePct,
			LastPrice:          lastPrice,
			QuoteVolume:        quoteVol,
		}:
		case <-ctx.Done():
			return
		}
	}
}

func (s *TickerStream) Conn() *client.WSConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn
}

func (s *TickerStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		err := s.conn.Close()
		s.conn = nil
		return err
	}
	return nil
}
