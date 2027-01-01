package swap

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"sync"

	"warden/exchange-clients/client"
	"warden/exchange-clients/config"
	"warden/exchange-clients/okx"
)

type TickerStream struct {
	wsURL string
	mu    sync.Mutex
	conn  *client.WSConn
	errCh chan error
}

func NewTickerStream(cfg config.MarketConfig) *TickerStream {
	return &TickerStream{wsURL: cfg.WsBaseURL}
}

func (s *TickerStream) Subscribe(ctx context.Context, symbols []string) (<-chan TickerUpdate, error) {
	args := make([]okx.SubArg, 0, len(symbols))
	for _, sym := range symbols {
		args = append(args, okx.SubArg{Channel: "tickers", InstId: sym})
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

	ch := make(chan TickerUpdate, 64)
	go s.readLoop(ctx, conn, ch)
	return ch, nil
}

func (s *TickerStream) Err() <-chan error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errCh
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

func (s *TickerStream) readLoop(ctx context.Context, conn *client.WSConn, ch chan<- TickerUpdate) {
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
		if data == nil {
			continue
		}

		var raw tickerMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			slog.Warn("okx ticker: unmarshal failed", "error", err)
			continue
		}
		if raw.Arg.Channel != "tickers" || len(raw.Data) == 0 {
			continue
		}

		for _, t := range raw.Data {
			update, err := parseTicker(t)
			if err != nil {
				slog.Warn("okx ticker: parse failed", "instId", t.InstId, "error", err)
				continue
			}
			select {
			case ch <- update:
			case <-ctx.Done():
				return
			}
		}
	}
}

func parseTicker(t tickerData) (TickerUpdate, error) {
	last, err := strconv.ParseFloat(t.Last, 64)
	if err != nil {
		return TickerUpdate{}, err
	}
	volCcy24h, err := strconv.ParseFloat(t.VolCcy24h, 64)
	if err != nil {
		return TickerUpdate{}, err
	}
	open24h, err := strconv.ParseFloat(t.Open24h, 64)
	if err != nil {
		return TickerUpdate{}, err
	}

	var change24hPct float64
	if open24h > 0 {
		change24hPct = (last - open24h) / open24h * 100
	}

	return TickerUpdate{
		Symbol:        t.InstId,
		LastPrice:     last,
		Volume24hUSDT: volCcy24h * last,
		Change24hPct:  change24hPct,
	}, nil
}

type tickerMessage struct {
	Arg  tickerArg    `json:"arg"`
	Data []tickerData `json:"data"`
}

type tickerArg struct {
	Channel string `json:"channel"`
	InstId  string `json:"instId"`
}

type tickerData struct {
	InstId    string `json:"instId"`
	Last      string `json:"last"`
	VolCcy24h string `json:"volCcy24h"`
	Open24h   string `json:"open24h"`
}
