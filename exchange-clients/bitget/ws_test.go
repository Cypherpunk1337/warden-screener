package bitget

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"warden/exchange-clients/client"
)

func TestSubscribePacedRespectsPayloadLimit(t *testing.T) {
	upgrader := websocket.Upgrader{}
	type received struct {
		size int
		args int
		at   time.Time
	}
	requests := make(chan received, 100)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var req wsRequest
			if json.Unmarshal(data, &req) != nil {
				t.Errorf("invalid request %s", data)
				return
			}
			requests <- received{size: len(data), args: len(req.Args), at: time.Now()}
		}
	}))
	defer server.Close()

	conn, err := client.DialWS(context.Background(), "ws"+strings.TrimPrefix(server.URL, "http"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	args := make([]Arg, 250)
	for i := range args {
		args[i] = Arg{InstType: "USDT-FUTURES", Channel: "candle1Dutc", InstId: "1000000BABYDOGEUSDT"}
	}
	if err := SubscribePaced(context.Background(), conn, args); err != nil {
		t.Fatal(err)
	}

	total, count := 0, 0
	var prev time.Time
	deadline := time.After(2 * time.Second)
	for total < len(args) {
		select {
		case r := <-requests:
			if r.size > subscribeMaxBytes {
				t.Fatalf("request %d is %d bytes", count, r.size)
			}
			if r.size < subscribeMaxBytes-200 && total+r.args < len(args) {
				t.Fatalf("request %d underfilled: %d bytes", count, r.size)
			}
			if count > 0 && r.at.Sub(prev) < subscribeInterval-20*time.Millisecond {
				t.Fatalf("requests %d and %d only %v apart", count-1, count, r.at.Sub(prev))
			}
			prev = r.at
			total += r.args
			count++
		case <-deadline:
			t.Fatalf("received %d of %d args", total, len(args))
		}
	}
	if total != len(args) {
		t.Fatalf("received %d args, want %d", total, len(args))
	}
}
