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

func TestGateFundingStream(t *testing.T) {
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		var sub struct {
			Channel string
			Payload []string
		}
		if conn.ReadJSON(&sub) != nil {
			return
		}
		if sub.Channel != "futures.tickers" || len(sub.Payload) != 2 {
			t.Errorf("incorrect subscription: %+v", sub)
			return
		}
		for _, m := range []string{
			`{"time":1789378591,"time_ms":1789378591080,"conn_id":"579c45481a9b3c1e","channel":"futures.tickers","event":"subscribe","payload":["BTC_USDT","ETH_USDT"],"result":{"status":"success"}}`,
			`{"time":1789378591,"time_ms":1789378591098,"channel":"futures.tickers","event":"update","result":[{"contract":"BTC_USDT","last":"77760.0","change_percentage":"1.3500","total_size":"645945354","volume_24h":"419218923","volume_24h_base":"41921","volume_24h_quote":"3236395018","volume_24h_settle":"3236395018","mark_price":"77764.0","funding_rate":"0.000079","funding_rate_indicative":"0.000079","funding_interval":28800,"funding_offset":0,"funding_next_apply":1789401600,"index_price":"77798.8","quanto_base_rate":"","low_24h":"76342.8","high_24h":"77964.5","price_type":"last","change_from":"24h","change_price":"1035.8","t":1789378590313,"event_type":"snapshot"},{"contract":"ETH_USDT","funding_rate":"-0.0001","funding_next_apply":1789390800}]}`,
		} {
			if conn.WriteMessage(websocket.TextMessage, []byte(m)) != nil {
				return
			}
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stream := NewFundingStream(config.MarketConfig{WsBaseURL: "ws" + strings.TrimPrefix(server.URL, "http")})
	updates, err := stream.Subscribe(ctx, []string{"BTC_USDT", "ETH_USDT"})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	var got []FundingUpdate
	for u := range updates {
		got = append(got, u)
	}
	if len(got) != 2 || got[0].Symbol != "BTC_USDT" || got[0].Rate != 0.000079 || got[0].NextFundingTime != 1789401600000 || got[1].Rate != -0.0001 || got[1].NextFundingTime != 1789390800000 {
		t.Fatalf("incorrect funding updates: %+v", got)
	}
}
