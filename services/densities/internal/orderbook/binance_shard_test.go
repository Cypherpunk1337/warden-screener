package orderbook

import (
	"testing"
	"time"
)

func TestBinanceFuturesShardResetKeepsOtherShards(t *testing.T) {
	m := NewBinanceFuturesManager("", 0, 1, nil, nil, nil, 10, time.Second, time.Millisecond)
	for sym, idx := range map[string]int{"AUSDT": 0, "BUSDT": 1} {
		m.books[sym] = &futuresBook{bids: map[float64]float64{1: 1}, asks: map[float64]float64{2: 1}, synced: true, lastUpdateID: 7}
		m.connMap[sym] = idx
	}

	symbols, generations := m.resetShard(0)

	if len(symbols) != 1 || symbols[0] != "AUSDT" || generations["AUSDT"] != 1 {
		t.Fatalf("only shard 0 symbols must be reset, got %v %v", symbols, generations)
	}
	if a := m.books["AUSDT"]; a.synced || a.lastUpdateID != 0 || a.generation != 1 {
		t.Fatalf("reset shard book must be unsynced with a new generation: %+v", a)
	}
	if b := m.books["BUSDT"]; !b.synced || b.lastUpdateID != 7 || b.generation != 0 {
		t.Fatalf("other shard book must stay untouched: %+v", b)
	}
}

func TestBinanceSpotShardResetKeepsOtherShards(t *testing.T) {
	m := NewBinanceSpotManager("", 0, 1, nil, nil, nil, 10, time.Second, time.Millisecond)
	for sym, idx := range map[string]int{"AUSDT": 0, "BUSDT": 1} {
		m.books[sym] = &spotBook{bids: map[float64]float64{1: 1}, asks: map[float64]float64{2: 1}, synced: true}
		m.connMap[sym] = idx
	}
	m.resetShard(1)
	if !m.books["AUSDT"].synced || m.books["BUSDT"].synced {
		t.Fatalf("only shard 1 must be reset")
	}
}

func TestAsterFuturesShardResetKeepsOtherShards(t *testing.T) {
	m := NewAsterFuturesManager("", 0, 1, nil, nil, nil, 10, time.Second, time.Millisecond)
	for sym, idx := range map[string]int{"AUSDT": 0, "BUSDT": 1} {
		m.books[sym] = &asterFuturesBook{bids: map[float64]float64{1: 1}, asks: map[float64]float64{2: 1}, synced: true}
		m.connMap[sym] = idx
	}
	m.resetShard(0)
	if m.books["AUSDT"].synced || !m.books["BUSDT"].synced {
		t.Fatalf("only shard 0 must be reset")
	}
}
