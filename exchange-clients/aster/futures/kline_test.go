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

func TestAsterKlineRows(t *testing.T) {
	klines, err := ParseKlines([]byte(`[[1788781200000,"100","110","90","105","2",1788781259999,"210",7,"1","120","0"]]`))
	if err != nil {
		t.Fatal(err)
	}
	k := klines[0]
	if k.OpenTime != 1788781200000 || k.CloseTime != 1788781259999 || k.Open != 100 || k.High != 110 || k.Low != 90 || k.Close != 105 || k.Volume != 2 || k.QuoteVolume != 210 || k.TradeCount != 7 || k.TakerBuyQuoteVolume != 120 {
		t.Fatalf("incorrect kline: %+v", k)
	}
	if _, err := ParseKlines([]byte(`[[1788781200000,"x","110","90","105","2",1788781259999,"210"]]`)); err == nil {
		t.Fatal("invalid price accepted")
	}
}

func TestAsterFetchKlinesRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/fapi/v1/klines" || q.Get("symbol") != "BTCUSDT" || q.Get("interval") != "1m" || q.Get("limit") != "2" || q.Get("endTime") != "1788781319999" {
			t.Errorf("incorrect request: %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		w.Write([]byte(`[[1788781200000,"100","110","90","105","2",1788781259999,"210",7,"1","120","0"]]`))
	}))
	defer server.Close()
	api := NewAPI(config.MarketConfig{BaseURL: server.URL}, server.Client())
	end := int64(1788781319999)
	klines, err := api.FetchKlines(context.Background(), "BTCUSDT", "1m", 2, &end)
	if err != nil || len(klines) != 1 {
		t.Fatalf("klines=%v err=%v", klines, err)
	}
}

func TestAsterKlineAndFundingStreams(t *testing.T) {
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		var sub struct {
			Method string
			Params []string
		}
		if conn.ReadJSON(&sub) != nil {
			return
		}
		messages := []string{`{"id":1,"result":null}`}
		switch sub.Params[0] {
		case "btcusdt@kline_1m":
			messages = append(messages,
				`{"e":"kline","E":1,"s":"BTCUSDT","k":{"t":1788781200000,"T":1788781259999,"s":"BTCUSDT","i":"1m","o":"100","c":"105","h":"110","l":"90","v":"2","n":7,"x":false,"q":"210","V":"1","Q":"120"}}`,
				`{"e":"kline","E":2,"s":"BTCUSDT","k":{"t":1788781200000,"T":1788781259999,"s":"BTCUSDT","i":"1m","o":"100","c":"106","h":"110","l":"90","v":"3","n":8,"x":true,"q":"318","V":"1","Q":"120"}}`)
		case "!markPrice@arr@1s":
			messages = append(messages, `[{"e":"markPriceUpdate","E":1,"s":"BTCUSDT","p":"1","i":"1","P":"1","r":"0.00010000","T":1788796800000},{"e":"markPriceUpdate","E":1,"s":"ETHUSDT","p":"1","i":"1","P":"1","r":"-0.00020000","T":1788796800000}]`)
		}
		for _, m := range messages {
			if conn.WriteMessage(websocket.TextMessage, []byte(m)) != nil {
				return
			}
		}
	}))
	defer server.Close()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	klines := NewKlineStream(config.MarketConfig{WsBaseURL: wsURL})
	updates, err := klines.Subscribe(ctx, []string{"btcusdt"}, "1m")
	if err != nil {
		t.Fatal(err)
	}
	defer klines.Close()
	var got []KlineUpdate
	for update := range updates {
		got = append(got, update)
	}
	if len(got) != 2 || got[0].IsClosed || !got[1].IsClosed || got[1].Kline.QuoteVolume != 318 || got[1].Interval != "1m" || got[1].Symbol != "BTCUSDT" {
		t.Fatalf("incorrect kline updates: %+v", got)
	}

	funding := NewFundingStream(config.MarketConfig{WsBaseURL: wsURL})
	rates, err := funding.Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer funding.Close()
	var fundings []FundingUpdate
	for update := range rates {
		fundings = append(fundings, update)
	}
	if len(fundings) != 2 || fundings[1].Symbol != "ETHUSDT" || fundings[1].Rate != -0.0002 || fundings[0].NextFundingTime != 1788796800000 {
		t.Fatalf("incorrect funding updates: %+v", fundings)
	}
}
