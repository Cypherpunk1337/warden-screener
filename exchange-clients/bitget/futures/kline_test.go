package futures

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"warden/exchange-clients/config"
)

func decodeKlineMessageReference(data []byte) (klineMessage, bool) {
	var msg klineMessage
	if err := json.Unmarshal(data, &msg); err != nil || (msg.Action != "update" && msg.Action != "snapshot") {
		return klineMessage{}, false
	}
	if msg.Action == "snapshot" && len(msg.Data) > 1 {
		msg.Data = msg.Data[len(msg.Data)-1:]
	}
	return msg, true
}

func TestBitgetFuturesKlineFastDecodeMatchesUnmarshal(t *testing.T) {
	file, err := os.Open("testdata/candle1m.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	var checked, snapshots int
	for scanner.Scan() {
		line := scanner.Bytes()
		want, wantOK := decodeKlineMessageReference(line)
		got, gotOK := decodeKlineMessageFast(line)
		if !wantOK {
			if gotOK {
				t.Fatalf("fast decoder accepted non-candle message: %s", line)
			}
			continue
		}
		if !gotOK || !reflect.DeepEqual(got, want) {
			t.Fatalf("decode mismatch\n got %+v\nwant %+v", got, want)
		}
		if want.Action == "snapshot" {
			snapshots++
		}
		checked++
	}
	if checked < 3 || snapshots == 0 {
		t.Fatalf("recorded traffic too small: checked=%d snapshots=%d", checked, snapshots)
	}
}

func TestBitgetFuturesKlineDecodeFallsBack(t *testing.T) {
	escaped := []byte(`{"action":"update","arg":{"instType":"USDT-FUTURES","channel":"candle1m","instId":"BTC` + string(rune(92)) + `u0055SDT"},"data":[["1789643820000","1","2","0.5","1.5","3","4","4"]],"ts":1}`)
	if _, ok := decodeKlineMessageFast(escaped); ok {
		t.Fatal("fast decoder must reject escaped strings")
	}
	msg, ok := decodeKlineMessage(escaped)
	if !ok || msg.Arg.InstId != "BTCUSDT" || len(msg.Data) != 1 {
		t.Fatalf("fallback failed: %+v %v", msg, ok)
	}
	numeric := []byte(`{"action":"update","arg":{"instType":"USDT-FUTURES","channel":"candle1m","instId":"BTCUSDT"},"data":[[1789643820000,"1","2","0.5","1.5","3","4","4"]],"ts":1}`)
	if _, ok := decodeKlineMessageFast(numeric); ok {
		t.Fatal("fast decoder must reject unquoted fields")
	}
}

func TestBitgetFuturesKlineRESTParse(t *testing.T) {
	klines, err := ParseKlines([]byte(`{"code":"00000","msg":"success","data":[["1789643280000","76317.2","76347.3","76315","76333.2","19.5331","1490758.35303"],["1789643340000","76333.2","76337.6","76326.1","76337.6","1.9579","149445.89984"]]}`), "1m")
	if err != nil {
		t.Fatal(err)
	}
	want := Kline{OpenTime: 1789643280000, CloseTime: 1789643339999, Open: 76317.2, High: 76347.3, Low: 76315, Close: 76333.2, Volume: 19.5331, QuoteVolume: 1490758.35303}
	if len(klines) != 2 || klines[0] != want || klines[1].OpenTime != 1789643340000 {
		t.Fatalf("unexpected klines: %+v", klines)
	}
	if _, err := ParseKlines([]byte(`{"code":"40034","msg":"param error","data":null}`), "1m"); err == nil {
		t.Fatal("api error accepted")
	}
	escaped, err := KlinesPath("哈基米USDT", "1m", 1, nil)
	if err != nil || strings.Contains(escaped, "哈基米") || !strings.Contains(escaped, "symbol=%E5%93%88%E5%9F%BA%E7%B1%B3USDT") {
		t.Fatalf("symbol not escaped: %q %v", escaped, err)
	}
	path, err := KlinesPath("BTCUSDT", "1d", 300, nil)
	if err != nil || !strings.Contains(path, "granularity=1Dutc") || !strings.Contains(path, "productType=usdt-futures") {
		t.Fatalf("unexpected path %q %v", path, err)
	}
}

func TestBitgetFuturesKlineStreamEmitsClosedOnRollover(t *testing.T) {
	upgrader := websocket.Upgrader{}
	subscribed := make(chan []map[string]string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		var req struct {
			Op   string              `json:"op"`
			Args []map[string]string `json:"args"`
		}
		if conn.ReadJSON(&req) != nil {
			return
		}
		subscribed <- req.Args
		row := func(ts, close string) string {
			return `["` + ts + `","100","110","90","` + close + `","2","200","200"]`
		}
		msg := func(action, channel string, rows ...string) string {
			return `{"action":"` + action + `","arg":{"instType":"USDT-FUTURES","channel":"` + channel + `","instId":"BTCUSDT"},"data":[` + strings.Join(rows, ",") + `],"ts":1}`
		}
		for _, m := range []string{
			`{"event":"subscribe","arg":{"instType":"USDT-FUTURES","channel":"candle1m","instId":"BTCUSDT"}}`,
			msg("snapshot", "candle1m", row("1789643160000", "99"), row("1789643220000", "100")),
			msg("snapshot", "candle5m", row("1789643100000", "100")),
			msg("update", "candle1m", row("1789643220000", "101")),
			msg("update", "candle1m", row("1789643280000", "102")),
			msg("update", "candle1m", row("1789643220000", "999")),
			msg("update", "candle1m", row("1789643280000", "103")),
			msg("update", "candle1m", row("1789643340000", "104")),
		} {
			if conn.WriteMessage(websocket.TextMessage, []byte(m)) != nil {
				return
			}
		}
		time.Sleep(time.Second)
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stream := NewKlineStream(config.MarketConfig{WsBaseURL: "ws" + strings.TrimPrefix(server.URL, "http")})
	ch, err := stream.Subscribe(ctx, []string{"BTCUSDT"}, []string{"1m", "5m"})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()

	args := <-subscribed
	if len(args) != 2 || args[0]["channel"] != "candle1m" || args[1]["channel"] != "candle5m" || args[0]["instType"] != "USDT-FUTURES" {
		t.Fatalf("unexpected subscription: %+v", args)
	}
	var got []KlineUpdate
	for len(got) < 2 {
		select {
		case u, ok := <-ch:
			if !ok {
				t.Fatalf("stream closed early, got %+v", got)
			}
			got = append(got, u)
		case <-ctx.Done():
			t.Fatalf("timeout, got %+v", got)
		}
	}
	if got[0].Kline.OpenTime != 1789643220000 || got[0].Kline.Close != 101 || !got[0].IsClosed || got[0].Interval != "1m" {
		t.Fatalf("unexpected first closed candle: %+v", got[0])
	}
	if got[1].Kline.OpenTime != 1789643280000 || got[1].Kline.Close != 103 || got[1].Kline.CloseTime != 1789643339999 {
		t.Fatalf("unexpected second closed candle: %+v", got[1])
	}
	select {
	case u, ok := <-ch:
		if ok {
			t.Fatalf("unexpected extra candle: %+v", u)
		}
	case <-time.After(200 * time.Millisecond):
	}
}
