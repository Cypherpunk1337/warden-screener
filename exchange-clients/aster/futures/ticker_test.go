package futures

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"warden/exchange-clients/config"
)

func TestAsterTickerStreamCaseCollisions(t *testing.T) {
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		var sub map[string]any
		if conn.ReadJSON(&sub) != nil {
			return
		}
		for _, m := range []string{
			`{"id":1,"result":null}`,
			`{"e":"24hrTicker","E":1789317302244,"s":"BTCUSDT","p":"-149.6","P":"-0.193","w":"77004.2","c":"77204.4","Q":"0.057","o":"77354.0","h":"77364.3","l":"76474.1","v":"4202.531","q":"323612701.85","O":1789230900000,"C":1789317302200,"F":147152604,"L":147207525,"n":54922}`,
		} {
			if conn.WriteMessage(websocket.TextMessage, []byte(m)) != nil {
				return
			}
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stream := NewTickerStream(config.MarketConfig{WsBaseURL: "ws" + strings.TrimPrefix(server.URL, "http")})
	updates, err := stream.Subscribe(ctx, []string{"btcusdt"})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	var got []TickerUpdate
	for update := range updates {
		got = append(got, update)
	}
	if len(got) != 1 || got[0].LastPrice != 77204.4 || got[0].QuoteVolume != 323612701.85 || got[0].PriceChangePercent != -0.193 {
		t.Fatalf("incorrect ticker updates: %+v", got)
	}
}
