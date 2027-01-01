package kucoin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestV2ConnPacesRequestsAndFiltersControlMessages(t *testing.T) {
	upgrader := websocket.Upgrader{}
	received := make(chan time.Time, 32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for _, m := range []string{
			`{"sessionId":"x","message":"welcome","pingInterval":18000}`,
			`{"id":"1","result":true}`,
			`{"id":"2","result":false,"reason":"symbols are not supported for topic obu"}`,
			`{"op":"pong","id": "p", "ts": 1}`,
			`{"T":"trade.SPOT", "P":1, "d":{"s":"BTC-USDT"}}`,
		} {
			conn.WriteMessage(websocket.TextMessage, []byte(m))
		}
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var req V2Request
			if json.Unmarshal(data, &req) != nil || req.Action != "SUBSCRIBE" || req.ID == "" {
				t.Errorf("unexpected request %s", data)
			}
			received <- time.Now()
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := DialV2(ctx, "ws"+strings.TrimPrefix(server.URL, "http"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	var data []byte
	for data == nil {
		if data, err = conn.ReadMessage(); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.HasPrefix(string(data), `{"T":"trade.SPOT"`) {
		t.Fatalf("control message leaked: %s", data)
	}

	reqs := make([]V2Request, 5)
	for i := range reqs {
		reqs[i] = V2Request{Action: "SUBSCRIBE", Channel: "trade", TradeType: "SPOT", Symbol: "BTC-USDT"}
	}
	start := time.Now()
	if err := conn.SendAll(ctx, reqs); err != nil {
		t.Fatal(err)
	}
	var last time.Time
	for i := 0; i < len(reqs); i++ {
		last = <-received
	}
	if elapsed := last.Sub(start); elapsed < 4*v2MessageInterval-20*time.Millisecond {
		t.Fatalf("requests not paced: %v", elapsed)
	}
}
