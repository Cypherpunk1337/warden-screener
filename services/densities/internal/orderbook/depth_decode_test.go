package orderbook

import (
	"bufio"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func readLines(t *testing.T, path string) [][]byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out [][]byte
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 1<<24)
	for sc.Scan() {
		out = append(out, append([]byte(nil), sc.Bytes()...))
	}
	return out
}

func trimOkxLevels(msg okxDepthMsg) okxDepthMsg {
	for i := range msg.Data {
		for _, levels := range []*[][]string{&msg.Data[i].Asks, &msg.Data[i].Bids} {
			for j, level := range *levels {
				if len(level) > 2 {
					(*levels)[j] = level[:2]
				}
			}
		}
	}
	return msg
}

func okxEquivalent(t *testing.T, line []byte) {
	t.Helper()
	var want okxDepthMsg
	wantErr := json.Unmarshal(line, &want)
	got, err := decodeOkxDepth(line)
	if (err != nil) != (wantErr != nil) {
		t.Fatalf("error mismatch for %s: %v vs %v", line, err, wantErr)
	}
	if wantErr == nil && !reflect.DeepEqual(got, trimOkxLevels(want)) {
		t.Fatalf("okx decode mismatch for %.200s", line)
	}
}

func kucoinEquivalent(t *testing.T, line []byte) {
	t.Helper()
	var want kucoinFuturesDepthMsg
	wantErr := json.Unmarshal(line, &want)
	got, err := decodeKucoinFuturesDepth(line)
	if (err != nil) != (wantErr != nil) {
		t.Fatalf("error mismatch for %s: %v vs %v", line, err, wantErr)
	}
	if wantErr == nil && got != want {
		t.Fatalf("kucoin decode mismatch for %s: %+v vs %+v", line, got, want)
	}
}

func TestDecodeOkxDepthMatchesUnmarshalOnRecordedTraffic(t *testing.T) {
	fast := 0
	for _, line := range readLines(t, "testdata/okx_swap_books.jsonl") {
		okxEquivalent(t, line)
		if _, ok := decodeOkxDepthFast(line); ok {
			fast++
		}
	}
	if fast == 0 {
		t.Fatalf("fast path never taken")
	}
}

func TestDecodeKucoinFuturesDepthMatchesUnmarshalOnRecordedTraffic(t *testing.T) {
	fast := 0
	for _, line := range readLines(t, "testdata/kucoin_futures_level2.jsonl") {
		kucoinEquivalent(t, line)
		if _, ok := decodeKucoinFuturesDepthFast(line); ok {
			fast++
		}
	}
	if fast == 0 {
		t.Fatalf("fast path never taken")
	}
}

func TestDecodeDepthFallsBackOnUnusualInput(t *testing.T) {
	okxCases := []string{
		`{"arg":{"channel":"books","instId":"A-B"},"action":"update","data":[{"asks":[["1","2","0","1"]],"bids":[],"ts":"5","seqId":2,"prevSeqId":1}]}`,
		` { "arg" : { "channel" : "books" , "instId" : "A-B" } , "action" : "update" , "data" : [ { "asks" : [ [ "1" , "2" ] ] , "bids" : [ ] , "ts" : "5" , "seqId" : 2 , "prevSeqId" : 1 } ] } `,
		`{"arg":{"channel":"books","instId":"A-B"},"action":"update","data":[{"asks":[],"bids":[],"ts":"5","seqId":"2","prevSeqId":1}]}`,
		`{"arg":{"channel":"books","instId":"A-B"},"data":[{"seqId":1.5}]}`,
		`{"event":"error","code":"60012","msg":"bad \"input\""}`,
		`{"arg":{"channel":"books"},"data":null}`,
		`not json`,
	}
	for _, c := range okxCases {
		okxEquivalent(t, []byte(c))
	}
	kucoinCases := []string{
		`{"topic":"/contractMarket/level2:XBTUSDTM","data":{"sequence":5,"change":"1,buy,2","timestamp":7}}`,
		`{"topic":"/contractMarket/level2:X\/Y","data":{"sequence":5,"change":"1,buy,2","timestamp":7}}`,
		`{"topic":"t","data":{"sequence":"5","change":"1,buy,2","timestamp":7}}`,
		`{"id":"1","type":"ack"}`,
		`{"topic":"t","data":null}`,
		`{"type":"pong","extra":[1,{"a":true},null,false,-1.5e3]}`,
	}
	for _, c := range kucoinCases {
		kucoinEquivalent(t, []byte(c))
	}
}

func trimKucoinSpot(msg kucoinSpotDepthMsg) kucoinSpotDepthMsg {
	for _, levels := range []*[][]string{&msg.Data.Changes.Asks, &msg.Data.Changes.Bids} {
		for j, level := range *levels {
			if len(level) > 2 {
				(*levels)[j] = level[:2]
			}
		}
	}
	return msg
}

func kucoinSpotEquivalent(t *testing.T, line []byte) {
	t.Helper()
	var want kucoinSpotDepthMsg
	wantErr := json.Unmarshal(line, &want)
	got, err := decodeKucoinSpotDepth(line)
	if (err != nil) != (wantErr != nil) {
		t.Fatalf("error mismatch for %s: %v vs %v", line, err, wantErr)
	}
	if wantErr == nil && !reflect.DeepEqual(got, trimKucoinSpot(want)) {
		t.Fatalf("kucoin spot decode mismatch for %.200s", line)
	}
}

func TestDecodeKucoinSpotDepthMatchesUnmarshalOnRecordedTraffic(t *testing.T) {
	fast := 0
	for _, line := range readLines(t, "testdata/kucoin_spot_level2.jsonl") {
		kucoinSpotEquivalent(t, line)
		if _, ok := decodeKucoinSpotDepthFast(line); ok {
			fast++
		}
	}
	if fast == 0 {
		t.Fatalf("fast path never taken")
	}
	for _, c := range []string{
		`{"data":{"changes":{"asks":[],"bids":[["1","2","3"]]},"sequenceEnd":"5","symbol":"A-B","time":1}}`,
		`{"data":{"changes":null,"symbol":"A-B"}}`,
		`{"type":"ack","id":"1"}`,
	} {
		kucoinSpotEquivalent(t, []byte(c))
	}
}
