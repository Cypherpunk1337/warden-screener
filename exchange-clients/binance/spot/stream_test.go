package spot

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

func TestSpotTradeWithoutNominalQuantity(t *testing.T) {
	server := spotStreamServer(t, "btcusdt@aggTrade", `{"e":"aggTrade","s":"BTCUSDT","p":"100","q":"2","T":1788781200000,"m":true,"f":10,"l":12}`)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	stream := NewAggTradeStream(config.MarketConfig{WsBaseURL: "ws" + strings.TrimPrefix(server.URL, "http")})
	defer stream.Close()
	updates, err := stream.Subscribe(ctx, []string{"btcusdt"})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case trade, ok := <-updates:
		if !ok || trade.Price != 100 || trade.Qty != 2 || trade.NominalQty != 2 || trade.FirstTradeID != 10 || trade.LastTradeID != 12 {
			t.Fatalf("incorrect spot trade: %+v", trade)
		}
	case <-ctx.Done():
		t.Fatal("spot trade was discarded")
	}
}

func TestSpotTickersUseIndividualStreams(t *testing.T) {
	server := spotStreamServer(t, "btcusdt@ticker", `{"e":"24hrTicker","s":"BTCUSDT","p":"2","P":"1.5","c":"100","q":"20000","n":42}`)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	stream := NewAllTickerStream(config.MarketConfig{WsBaseURL: "ws" + strings.TrimPrefix(server.URL, "http")})
	defer stream.Close()
	updates, err := stream.Subscribe(ctx, []string{"BTCUSDT"})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case ticker, ok := <-updates:
		if !ok || ticker.QuoteVolume != 20000 || ticker.TradeCount24h != 42 || ticker.PriceChangePercent != 1.5 {
			t.Fatalf("incorrect spot ticker: %+v", ticker)
		}
	case <-ctx.Done():
		t.Fatal("spot ticker was discarded")
	}
}

func spotStreamServer(t *testing.T, expectedTopic, payload string) *httptest.Server {
	t.Helper()
	upgrader := websocket.Upgrader{}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		var request struct {
			Params []string `json:"params"`
		}
		if err := conn.ReadJSON(&request); err != nil {
			t.Error(err)
			return
		}
		if len(request.Params) != 1 || request.Params[0] != expectedTopic {
			t.Errorf("unexpected subscription: %+v", request)
			return
		}
		if err := conn.WriteMessage(websocket.TextMessage, []byte(payload)); err != nil {
			t.Error(err)
		}
	}))
}
