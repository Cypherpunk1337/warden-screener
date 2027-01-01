package spot

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestSpotSubscriptionBatches(t *testing.T) {
	received := make(chan []string, 3)
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		for i := 0; i < 3; i++ {
			var request struct {
				Op   string   `json:"op"`
				Args []string `json:"args"`
			}
			if err := conn.ReadJSON(&request); err != nil {
				t.Error(err)
				return
			}
			if request.Op != "subscribe" || len(request.Args) > 10 {
				t.Errorf("invalid subscription: %+v", request)
			}
			received <- request.Args
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	args := make([]string, 21)
	for i := range args {
		args[i] = fmt.Sprintf("tickers.SYMBOL%dUSDT", i)
	}
	conn, err := dialAndSubscribe(ctx, "ws"+strings.TrimPrefix(server.URL, "http"), args)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var all []string
	for i := 0; i < 3; i++ {
		select {
		case batch := <-received:
			all = append(all, batch...)
		case <-ctx.Done():
			t.Fatal("subscription topics missing")
		}
	}
	if strings.Join(all, ",") != strings.Join(args, ",") {
		t.Fatalf("lost subscription topics: %v", all)
	}
}
