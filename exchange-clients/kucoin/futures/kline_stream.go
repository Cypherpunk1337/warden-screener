package futures

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"sync"

	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
	"warden/exchange-clients/kucoin"
)

type KlineStream struct {
	wsURL string
	mu    sync.Mutex
	conn  *kucoin.V2Conn
	errCh chan error
}

func NewKlineStream(cfg config.MarketConfig) *KlineStream {
	return &KlineStream{wsURL: cfg.WsBaseURL}
}

func (s *KlineStream) Subscribe(ctx context.Context, symbols []string, intervals []string) (<-chan KlineUpdate, error) {
	byName := make(map[string]string, len(intervals))
	reqs := make([]kucoin.V2Request, 0, len(symbols)*len(intervals))
	for _, interval := range intervals {
		name := IntervalName(interval)
		if name == "" {
			return nil, fmt.Errorf("unsupported interval: %s", interval)
		}
		byName[name] = interval
		for _, sym := range symbols {
			reqs = append(reqs, kucoin.V2Request{Action: "SUBSCRIBE", Channel: "kline", TradeType: TradeType, Symbol: sym, Interval: name})
		}
	}

	conn, err := kucoin.DialV2(ctx, s.wsURL)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	if s.conn != nil {
		s.conn.Close()
	}
	s.conn = conn
	s.errCh = make(chan error, client.StreamBuffer)
	errCh := s.errCh
	s.mu.Unlock()

	ch := make(chan KlineUpdate, client.StreamBuffer)
	go s.readLoop(ctx, conn, ch, errCh, byName)
	go func() {
		if err := conn.SendAll(ctx, reqs); err != nil && ctx.Err() == nil {
			slog.Warn("kucoin futures kline: subscribe failed, closing connection", "error", err)
			conn.Close()
		}
	}()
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

type klineKey struct {
	symbol   string
	interval string
}

func (s *KlineStream) readLoop(ctx context.Context, conn *kucoin.V2Conn, ch chan<- KlineUpdate, errCh chan<- error, byName map[string]string) {
	defer close(ch)
	pending := make(map[klineKey]Kline)
	for {
		data, err := conn.ReadMessage()
		if err != nil {
			select {
			case errCh <- err:
			default:
			}
			return
		}
		if data == nil {
			continue
		}
		msg, ok := parseKlineMessage(data)
		if !ok {
			continue
		}
		interval, ok := byName[msg.interval]
		if !ok {
			continue
		}
		key := klineKey{symbol: msg.symbol, interval: interval}
		prev, exists := pending[key]
		if exists && msg.kline.OpenTime < prev.OpenTime {
			continue
		}
		pending[key] = msg.kline
		if exists && msg.kline.OpenTime > prev.OpenTime {
			select {
			case ch <- KlineUpdate{Symbol: msg.symbol, Interval: interval, Kline: prev, IsClosed: true}:
			case <-ctx.Done():
				return
			}
		}
		select {
		case ch <- KlineUpdate{Symbol: msg.symbol, Interval: interval, Kline: msg.kline}:
		case <-ctx.Done():
			return
		}
	}
}

type klineMessage struct {
	symbol   string
	interval string
	kline    Kline
}

func parseKlineMessage(data []byte) (klineMessage, bool) {
	var raw struct {
		Type string `json:"T"`
		Data struct {
			Symbol      string `json:"s"`
			Flag        bool   `json:"S"`
			Interval    string `json:"i"`
			OpenTime    int64  `json:"O"`
			CloseTime   int64  `json:"C"`
			Open        string `json:"o"`
			High        string `json:"h"`
			Low         string `json:"l"`
			Close       string `json:"c"`
			Volume      string `json:"v"`
			QuoteVolume string `json:"a"`
		} `json:"d"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		slog.Warn("kucoin futures kline: unmarshal failed", "error", err)
		return klineMessage{}, false
	}
	if raw.Type != "kline."+TradeType || raw.Data.Symbol == "" || raw.Data.OpenTime <= 0 {
		return klineMessage{}, false
	}
	k := Kline{OpenTime: raw.Data.OpenTime * 1000, CloseTime: raw.Data.CloseTime*1000 - 1}
	fields := []struct {
		raw string
		dst *float64
	}{
		{raw.Data.Open, &k.Open},
		{raw.Data.High, &k.High},
		{raw.Data.Low, &k.Low},
		{raw.Data.Close, &k.Close},
		{raw.Data.Volume, &k.Volume},
		{raw.Data.QuoteVolume, &k.QuoteVolume},
	}
	for _, f := range fields {
		v, err := strconv.ParseFloat(f.raw, 64)
		if err != nil {
			return klineMessage{}, false
		}
		*f.dst = v
	}
	return klineMessage{symbol: raw.Data.Symbol, interval: raw.Data.Interval, kline: k}, true
}
