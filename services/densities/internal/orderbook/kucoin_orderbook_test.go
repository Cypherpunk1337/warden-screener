package orderbook

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	exchConfig "warden/exchange-clients/config"
	kucoinFutures "warden/exchange-clients/kucoin/futures"
)

func TestKucoinSpotHandleDepthUpdateMaintainsBestLevelsAndBootstrap(t *testing.T) {
	m := &KucoinSpotManager{
		books: map[string]*kucoinSpotBook{
			"BTC-USDT": {
				bids:           map[float64]float64{100: 1, 99: 2},
				asks:           map[float64]float64{101: 1, 102: 2},
				bestBid:        bestLevel{price: 100, qty: 1, ok: true},
				bestAsk:        bestLevel{price: 101, qty: 1, ok: true},
				lastSequenceID: 10,
				synced:         true,
				bootstrap:      true,
			},
		},
	}

	delta := m.handleDepthUpdate([]byte(`{"data":{"sequenceStart":11,"sequenceEnd":12,"symbol":"BTC-USDT","time":1234,"changes":{"bids":[["101","3"],["100","0"]],"asks":[["101","0"],["100.5","4"]]}}}`))
	if delta.Symbol != "BTC-USDT" {
		t.Fatalf("expected symbol BTC-USDT, got %q", delta.Symbol)
	}
	if !delta.Bootstrap {
		t.Fatal("expected bootstrap delta after initial sync")
	}
	if len(delta.Bids) != 2 || len(delta.Asks) != 2 {
		t.Fatalf("expected changed levels to be preserved in delta, got bids=%d asks=%d", len(delta.Bids), len(delta.Asks))
	}

	book := m.books["BTC-USDT"]
	if book.bestBid.price != 101 || book.bestBid.qty != 3 {
		t.Fatalf("expected best bid 101/3, got %v/%v", book.bestBid.price, book.bestBid.qty)
	}
	if book.bestAsk.price != 100.5 || book.bestAsk.qty != 4 {
		t.Fatalf("expected best ask 100.5/4, got %v/%v", book.bestAsk.price, book.bestAsk.qty)
	}
	if book.bootstrap {
		t.Fatal("expected bootstrap flag to be cleared after first delta")
	}
	if book.lastSequenceID != 12 {
		t.Fatalf("expected last sequence id 12, got %d", book.lastSequenceID)
	}
}

func TestKucoinFuturesHandleDepthUpdateAppliesMultiplierAndBootstrap(t *testing.T) {
	m := &KucoinFuturesManager{
		multipliers: map[string]float64{"XBTUSDTM": 2},
		books: map[string]*kucoinFuturesBook{
			"XBTUSDTM": {
				mult:           2,
				bids:           map[float64]float64{100: 2, 99: 4},
				asks:           map[float64]float64{101: 2, 102: 4},
				bestBid:        bestLevel{price: 100, qty: 2, ok: true},
				bestAsk:        bestLevel{price: 101, qty: 2, ok: true},
				lastSequenceID: 20,
				synced:         true,
				bootstrap:      true,
			},
		},
	}

	delta := m.handleDepthUpdate([]byte(`{"topic":"/contractMarket/level2:XBTUSDTM","data":{"sequence":21,"change":"100.5,sell,1.5","timestamp":2234}}`))
	if delta.Symbol != "XBTUSDTM" {
		t.Fatalf("expected symbol XBTUSDTM, got %q", delta.Symbol)
	}
	if !delta.Bootstrap {
		t.Fatal("expected bootstrap delta after initial sync")
	}
	if len(delta.Bids) != 0 || len(delta.Asks) != 1 {
		t.Fatalf("expected single changed ask level in delta, got bids=%d asks=%d", len(delta.Bids), len(delta.Asks))
	}
	if delta.Asks[0].Price != 100.5 || delta.Asks[0].Qty != 3 {
		t.Fatalf("expected adjusted ask delta 100.5/3, got %v/%v", delta.Asks[0].Price, delta.Asks[0].Qty)
	}

	book := m.books["XBTUSDTM"]
	if book.bestAsk.price != 100.5 || book.bestAsk.qty != 3 {
		t.Fatalf("expected best ask 100.5/3, got %v/%v", book.bestAsk.price, book.bestAsk.qty)
	}
	if book.bestBid.price != 100 || book.bestBid.qty != 2 {
		t.Fatalf("expected unchanged best bid 100/2, got %v/%v", book.bestBid.price, book.bestBid.qty)
	}
	if book.bootstrap {
		t.Fatal("expected bootstrap flag to be cleared after first delta")
	}
	if book.lastSequenceID != 21 {
		t.Fatalf("expected last sequence id 21, got %d", book.lastSequenceID)
	}
}

func TestKucoinTopicsBatchSymbols(t *testing.T) {
	symbols := make([]string, kucoinSymbolsPerTopic+5)
	for i := range symbols {
		symbols[i] = fmt.Sprintf("SYM%d-USDT", i)
	}
	topics := kucoinTopics("/market/level2:", symbols)
	if len(topics) != 2 {
		t.Fatalf("expected 2 topics, got %d", len(topics))
	}
	first := strings.TrimPrefix(topics[0], "/market/level2:")
	second := strings.TrimPrefix(topics[1], "/market/level2:")
	if n := len(strings.Split(first, ",")); n != kucoinSymbolsPerTopic {
		t.Fatalf("first topic holds %d symbols", n)
	}
	if n := len(strings.Split(second, ",")); n != 5 {
		t.Fatalf("second topic holds %d symbols", n)
	}
	if first == topics[0] || !strings.HasPrefix(topics[1], "/market/level2:") {
		t.Fatal("topic prefix missing")
	}
	if kucoinTopics("/market/level2:", nil) != nil && len(kucoinTopics("/market/level2:", nil)) != 0 {
		t.Fatal("empty symbols must produce no topics")
	}
}

func TestKucoinSpotKeepsShardForAddedSymbol(t *testing.T) {
	m := NewKucoinSpotManager(nil, nil, nil, 100, time.Second)
	m.shards = []int{kucoinSymbolsPerConn}
	m.books["BTC-USDT"] = m.newBook(0, "BTC-USDT")

	shard, started := m.leastLoadedShard()
	if shard != 1 || !started {
		t.Fatalf("new shard expected, got shard=%d started=%v", shard, started)
	}
	m.shards[shard]++
	m.books["ETH-USDT"] = m.newBook(shard, "ETH-USDT")

	if got := m.shardSymbols(1); len(got) != 1 || got[0] != "ETH-USDT" {
		t.Fatalf("shard 1 symbols: %v", got)
	}
	if got := m.shardSymbols(0); len(got) != 1 || got[0] != "BTC-USDT" {
		t.Fatalf("shard 0 symbols: %v", got)
	}
}

func TestKucoinFuturesNewBookTakesMultiplier(t *testing.T) {
	m := NewKucoinFuturesManager(nil, map[string]float64{"XBTUSDTM": 0.001}, nil, nil, 100, time.Second)
	if b := m.newBook(0, "XBTUSDTM"); b.mult != 0.001 {
		t.Fatalf("expected contract multiplier 0.001, got %v", b.mult)
	}
	if b := m.newBook(0, "UNKNOWNUSDTM"); b.mult != 1 {
		t.Fatalf("expected fallback multiplier 1, got %v", b.mult)
	}
}

func TestKucoinFuturesLoadSnapshotAppliesMultiplierAndBuffer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("symbol") != "XBTUSDTM" {
			t.Errorf("unexpected snapshot request %s", r.URL)
		}
		w.Write([]byte(`{"code":"200000","data":{"sequence":100,"symbol":"XBTUSDTM","bids":[[100,2000],[99,1000]],"asks":[[101,3000]]}}`))
	}))
	defer server.Close()

	api := kucoinFutures.NewAPI(exchConfig.MarketConfig{BaseURL: server.URL}, server.Client())
	m := NewKucoinFuturesManager(api, map[string]float64{"XBTUSDTM": 0.001}, nil, nil, 100, time.Second)
	book := m.newBook(0, "XBTUSDTM")
	book.buffer = []kucoinFuturesBuffered{
		{sequence: 100, price: 100, qty: 9000, side: "buy"},
		{sequence: 101, price: 102, qty: 4000, side: "sell"},
	}
	m.books["XBTUSDTM"] = book

	if err := m.loadSnapshot(context.Background(), "XBTUSDTM"); err != nil {
		t.Fatal(err)
	}
	if book.bids[100] != 2 || book.bids[99] != 1 || book.asks[101] != 3 {
		t.Fatalf("snapshot levels must use contract multiplier: bids=%v asks=%v", book.bids, book.asks)
	}
	if book.asks[102] != 4 {
		t.Fatalf("buffered delta must be applied with multiplier: asks=%v", book.asks)
	}
	if !book.synced || book.loading || book.lastSequenceID != 101 || len(book.buffer) != 0 {
		t.Fatalf("unexpected book state: synced=%v loading=%v seq=%d buffer=%d", book.synced, book.loading, book.lastSequenceID, len(book.buffer))
	}
	if book.bestBid.price != 100 || book.bestAsk.price != 101 {
		t.Fatalf("unexpected best levels: %v %v", book.bestBid, book.bestAsk)
	}

	plain := m.newBook(0, "XBTUSDTM")
	m.books["XBTUSDTM"] = plain
	if err := m.loadSnapshot(context.Background(), "XBTUSDTM"); err != nil {
		t.Fatal(err)
	}
	if plain.lastSequenceID != 100 {
		t.Fatalf("snapshot sequence must be kept without buffered deltas, got %d", plain.lastSequenceID)
	}
}
