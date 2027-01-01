package orderbook

import (
	"encoding/json"
	"reflect"
	"testing"
)

func trimLevels(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			trimLevels(v.Elem())
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			trimLevels(v.Field(i))
		}
	case reflect.Slice:
		if v.Type() == reflect.TypeOf([][]string{}) {
			for i := 0; i < v.Len(); i++ {
				if level := v.Index(i); level.Len() > 2 {
					level.Set(level.Slice(0, 2))
				}
			}
			return
		}
		for i := 0; i < v.Len(); i++ {
			trimLevels(v.Index(i))
		}
	}
}

func checkDecoder[T any](t *testing.T, name string, lines [][]byte, decode func([]byte) (T, error), fast func([]byte) (T, bool)) {
	t.Helper()
	fastCount := 0
	for _, line := range lines {
		var want T
		wantErr := json.Unmarshal(line, &want)
		got, err := decode(line)
		if (err != nil) != (wantErr != nil) {
			t.Fatalf("%s: error mismatch for %.200s: %v vs %v", name, line, err, wantErr)
		}
		if wantErr != nil {
			continue
		}
		trimLevels(reflect.ValueOf(&want))
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: mismatch for %.300s\n got %+v\nwant %+v", name, line, got, want)
		}
		if _, ok := fast(line); ok {
			fastCount++
		}
	}
	if fastCount == 0 {
		t.Fatalf("%s: fast path never taken", name)
	}
}

func withCases(t *testing.T, path string, extra ...string) [][]byte {
	lines := readLines(t, path)
	for _, c := range extra {
		lines = append(lines, []byte(c))
	}
	return lines
}

func TestDecodeBinanceDepthMatchesUnmarshal(t *testing.T) {
	extra := []string{
		`{"e":"depthUpdate","E":"1","s":"X","U":1,"u":2,"b":[],"a":[]}`,
		`{"e":"depthUpdate","E":1,"s":"X","U":1,"u":2,"b":[["1","2"]],"a":[]}`,
		`{"result":null,"id":1}`,
		`{"e":"depthUpdate","E":1,"T":2,"pu":3,"ps":"X","s":"X","U":1,"u":2,"b":[["1.5","0"]],"a":[["2","3"]]}`,
	}
	for _, path := range []string{"testdata/binance_futures_depth.jsonl", "testdata/binance_spot_depth.jsonl", "testdata/aster_futures_depth.jsonl", "testdata/aster_spot_depth.jsonl"} {
		checkDecoder(t, path, withCases(t, path, extra...), decodeBinanceDepth, decodeBinanceDepthFast)
	}
}

func TestDecodeBybitDepthMatchesUnmarshal(t *testing.T) {
	extra := []string{
		`{"topic":"orderbook.1000.X","type":"delta","ts":1,"data":{"s":"X","b":[],"a":[],"u":"5"}}`,
		`{"success":true,"ret_msg":"","conn_id":"a","op":"subscribe"}`,
		`{"topic":"t","data":null}`,
	}
	for _, path := range []string{"testdata/bybit_linear_orderbook.jsonl", "testdata/bybit_spot_orderbook.jsonl"} {
		checkDecoder(t, path, withCases(t, path, extra...), decodeBybitDepth, decodeBybitDepthFast)
	}
}

func TestDecodeBitgetDepthMatchesUnmarshal(t *testing.T) {
	extra := []string{
		`{"event":"subscribe","arg":{"instType":"SPOT","channel":"books","instId":"BTCUSDT"}}`,
		`{"action":"update","arg":{"instId":"A\/B"},"data":[{"bids":[],"asks":[],"ts":"1"}]}`,
		`{"action":"update","arg":null,"data":[]}`,
	}
	for _, path := range []string{"testdata/bitget_futures_books.jsonl", "testdata/bitget_spot_books.jsonl"} {
		checkDecoder(t, path, withCases(t, path, extra...), decodeBitgetDepth, decodeBitgetDepthFast)
	}
}

func TestDecodeGateDepthMatchesUnmarshal(t *testing.T) {
	extra := []string{
		`{"channel":"spot.obu","result":{"t":1,"full":"true","s":"ob.X.400"}}`,
		`{"channel":"spot.obu","result":null}`,
		`{"channel":"spot.obu","event":"update","result":{"t":1,"full":true,"s":"ob.X.400","U":1,"u":2,"b":[["1","2"]],"a":[]}}`,
	}
	for _, path := range []string{"testdata/gate_futures_obu.jsonl", "testdata/gate_spot_obu.jsonl"} {
		checkDecoder(t, path, withCases(t, path, extra...), decodeGateDepth, decodeGateDepthFast)
	}
}
