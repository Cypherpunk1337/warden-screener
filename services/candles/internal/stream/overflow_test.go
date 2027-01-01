package stream

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	binancespot "warden/exchange-clients/binance/spot"
	okxswap "warden/exchange-clients/okx/swap"
)

func TestWriteFailureClosesCandleStream(t *testing.T) {
	failure := errors.New("write queue full")
	cases := []struct {
		name    string
		payload string
		run     func(context.Context, string) error
	}{
		{
			name:    "binance_spot",
			payload: `{"e":"kline","s":"BTCUSDT","k":{"i":"1m","t":0,"T":59999,"o":"1","h":"2","l":"1","c":"2","v":"3","q":"6","n":1,"Q":"2","x":true}}`,
			run: func(ctx context.Context, url string) error {
				m := NewBinanceSpotStreamManager(url, 1, []string{"1m"}, nil, func(binancespot.KlineUpdate) error { return failure })
				return m.streamBatch(ctx, []string{"btcusdt"}, "1m", false)
			},
		},
		{
			name:    "okx_swap",
			payload: `{"arg":{"channel":"candle1m","instId":"BTC-USDT-SWAP"},"data":[["0","1","2","1","2","3","3","6","1"]]}`,
			run: func(ctx context.Context, url string) error {
				m := NewOkxStreamManager(url, 1, []string{"1m"}, nil, func(okxswap.KlineUpdate) error { return failure })
				return m.streamBatch(ctx, []string{"BTC-USDT-SWAP"}, "1m", false)
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			closed := make(chan struct{})
			upgrader := websocket.Upgrader{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer close(closed)
				conn, err := upgrader.Upgrade(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer conn.Close()
				if _, _, err := conn.ReadMessage(); err != nil {
					t.Error(err)
					return
				}
				if err := conn.WriteMessage(websocket.TextMessage, []byte(tc.payload)); err != nil {
					t.Error(err)
					return
				}
				for {
					if _, _, err := conn.ReadMessage(); err != nil {
						return
					}
				}
			}))
			defer server.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := tc.run(ctx, "ws"+strings.TrimPrefix(server.URL, "http")); !errors.Is(err, failure) {
				t.Fatalf("write error did not reach reconnect loop: %v", err)
			}
			select {
			case <-closed:
			case <-ctx.Done():
				t.Fatal("failed stream left websocket open")
			}
		})
	}
}
