package futures

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"warden/exchange-clients/config"
)

func TestGateCandleVolumesAndOrder(t *testing.T) {
	candles, err := ParseKlines([]byte(`[{"t":1788781200,"o":"100","h":"110","l":"90","c":"105","v":200,"sum":"210"},{"t":"1788781260","o":"105","h":"110","l":"95","c":"106","v":"300","sum":318}]`), "1m")
	if err != nil {
		t.Fatal(err)
	}
	if len(candles) != 2 || candles[0].OpenTime != 1788781260000 || candles[1].OpenTime != 1788781200000 {
		t.Fatalf("unexpected order: %+v", candles)
	}
	c := candles[1]
	if c.Open != 100 || c.Close != 105 || c.High != 110 || c.Low != 90 || c.Volume != 200 || c.QuoteVolume != 210 || c.CloseTime != 1788781259999 {
		t.Fatalf("incorrect OHLCV: %+v", c)
	}
	if _, err := ParseKlines([]byte(`[{"t":1788781200,"o":"100","h":"110","l":"90","c":"105","v":200,"sum":"210"},{"t":"1788781260","o":"105","h":"110","l":"95","c":"106","v":"300","sum":318}]`), "1s"); err == nil {
		t.Fatal("unsupported interval accepted")
	}
	bad := strings.Replace(`[{"t":1788781200,"o":"100","h":"110","l":"90","c":"105","v":200,"sum":"210"},{"t":"1788781260","o":"105","h":"110","l":"95","c":"106","v":"300","sum":318}]`, `"110"`, `"99"`, 1)
	if _, err := ParseKlines([]byte(bad), "1m"); err == nil {
		t.Fatal("invalid high accepted")
	}
}

func TestGateCandlePaginationBoundary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("limit") != "" || q.Get("from") != "1788781200" || q.Get("to") != "1788781319" {
			t.Errorf("incorrect window: %s", r.URL.RawQuery)
		}
		w.Write([]byte(`[{"t":1788781200,"o":"100","h":"110","l":"90","c":"105","v":200,"sum":"210"},{"t":"1788781260","o":"105","h":"110","l":"95","c":"106","v":"300","sum":318}]`))
	}))
	defer server.Close()
	api := NewAPI(config.MarketConfig{BaseURL: server.URL}, server.Client())
	end := int64(1788781320000)
	if _, err := api.FetchKlines(context.Background(), "BTC_USDT", "1m", 2, &end); err != nil {
		t.Fatal(err)
	}
}

func TestGateCandleRolloverAndClosedDeduplication(t *testing.T) {
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		var subscription struct {
			Channel string
			Payload []string
		}
		if conn.ReadJSON(&subscription) != nil {
			return
		}
		if subscription.Channel != "futures.candlesticks" || len(subscription.Payload) != 2 || subscription.Payload[0] != "1m" || subscription.Payload[1] != "BTC_USDT" {
			t.Errorf("incorrect subscription: %+v", subscription)
			return
		}
		first := `[{"t":1788781200,"n":"1m_BTC_USDT","o":"100","h":"110","l":"90","c":"105","v":"200","a":"210"}]`
		second := strings.ReplaceAll(first, "1788781200", "1788781260")
		for _, row := range []string{first, second, first, strings.ReplaceAll(second, `"n":`, `"w":true,"n":`), second} {
			if conn.WriteJSON(map[string]interface{}{"channel": "futures.candlesticks", "event": "update", "result": json.RawMessage(row)}) != nil {
				return
			}
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stream := NewKlineStream(config.MarketConfig{WsBaseURL: "ws" + strings.TrimPrefix(server.URL, "http")})
	updates, err := stream.Subscribe(ctx, []string{"BTC_USDT"}, "1m")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	var got []KlineUpdate
	for {
		select {
		case update, ok := <-updates:
			if !ok {
				if len(got) != 4 || got[0].IsClosed || !got[1].IsClosed || got[2].IsClosed || !got[3].IsClosed {
					t.Fatalf("incorrect rollover/dedup: %+v", got)
				}
				return
			}
			got = append(got, update)
		case <-ctx.Done():
			t.Fatal("stream did not finish")
		}
	}
}
