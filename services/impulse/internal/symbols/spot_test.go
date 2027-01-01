package symbols

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSpotSymbolsWithoutContractMultiplier(t *testing.T) {
	for _, exchange := range []string{"gate", "okx"} {
		t.Run(exchange, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if exchange == "gate" {
					w.Write([]byte(`[{"symbol":"BTC_USDT","base_asset":"BTC","status":"tradable"}]`))
				} else {
					w.Write([]byte(`[{"symbol":"BTC-USDT","base_asset":"BTC","status":"live"}]`))
				}
			}))
			defer server.Close()
			store := NewStore()
			var err error
			if exchange == "gate" {
				err = NewGateSync(server.URL, "spot", store).InitialLoad(context.Background())
			} else {
				err = NewOkxSync(server.URL, "spot", store).InitialLoad(context.Background())
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := len(store.GetTrading()); got != 1 {
				t.Fatalf("spot symbol discarded: got %d", got)
			}
		})
	}
}
