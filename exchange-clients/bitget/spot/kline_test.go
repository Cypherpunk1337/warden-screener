package spot

import (
	"bufio"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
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

func TestBitgetSpotKlineFastDecodeMatchesUnmarshal(t *testing.T) {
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

func TestBitgetSpotKlineRESTParse(t *testing.T) {
	klines, err := ParseKlines([]byte(`{"code":"00000","msg":"success","data":[["1789643280000","76357.7","76373.78","76346.43","76369.18","4.609312","351944.21360892","351944.21360892"]]}`), "1m")
	if err != nil {
		t.Fatal(err)
	}
	want := Kline{OpenTime: 1789643280000, CloseTime: 1789643339999, Open: 76357.7, High: 76373.78, Low: 76346.43, Close: 76369.18, Volume: 4.609312, QuoteVolume: 351944.21360892}
	if len(klines) != 1 || klines[0] != want {
		t.Fatalf("unexpected klines: %+v", klines)
	}
	for interval, granularity := range map[string]string{"1m": "granularity=1min", "1h": "granularity=1h", "1d": "granularity=1Dutc"} {
		path, err := KlinesPath("BTCUSDT", interval, 1000, nil)
		if err != nil || !strings.HasPrefix(path, "/api/v2/spot/market/candles?") || !strings.Contains(path, granularity) {
			t.Fatalf("unexpected path for %s: %q %v", interval, path, err)
		}
	}
}
