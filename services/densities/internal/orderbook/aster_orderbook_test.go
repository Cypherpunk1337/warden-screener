package orderbook

import "testing"

func TestAsterSpotHandleDepthUpdateMaintainsBestLevelsAndBootstrap(t *testing.T) {
	m := &AsterSpotManager{
		books: map[string]*asterSpotBook{
			"BTCUSDT": {
				bids:         map[float64]float64{100: 1, 99: 2},
				asks:         map[float64]float64{101: 1, 102: 2},
				bestBid:      bestLevel{price: 100, qty: 1, ok: true},
				bestAsk:      bestLevel{price: 101, qty: 1, ok: true},
				lastUpdateID: 10,
				synced:       true,
				bootstrap:    true,
			},
		},
	}

	delta := m.handleDepthUpdate([]byte(`{"e":"depthUpdate","E":1234,"s":"BTCUSDT","U":11,"u":12,"b":[["101","3"],["100","0"]],"a":[["101","0"],["100.5","4"]]}`))
	if delta.Symbol != "BTCUSDT" {
		t.Fatalf("expected symbol BTCUSDT, got %q", delta.Symbol)
	}
	if !delta.Bootstrap {
		t.Fatal("expected bootstrap delta after initial sync")
	}
	if len(delta.Bids) != 2 || len(delta.Asks) != 2 {
		t.Fatalf("expected changed levels to be preserved in delta, got bids=%d asks=%d", len(delta.Bids), len(delta.Asks))
	}

	book := m.books["BTCUSDT"]
	if book.bestBid.price != 101 || book.bestBid.qty != 3 {
		t.Fatalf("expected best bid 101/3, got %v/%v", book.bestBid.price, book.bestBid.qty)
	}
	if book.bestAsk.price != 100.5 || book.bestAsk.qty != 4 {
		t.Fatalf("expected best ask 100.5/4, got %v/%v", book.bestAsk.price, book.bestAsk.qty)
	}
	if book.bootstrap {
		t.Fatal("expected bootstrap flag to be cleared after first delta")
	}
	if book.lastUpdateID != 12 {
		t.Fatalf("expected last update id 12, got %d", book.lastUpdateID)
	}
}

func TestAsterFuturesHandleDepthUpdateMaintainsBestLevelsAndBootstrap(t *testing.T) {
	m := &AsterFuturesManager{
		books: map[string]*asterFuturesBook{
			"BTCUSDT": {
				bids:         map[float64]float64{100: 1, 99: 2},
				asks:         map[float64]float64{101: 1, 102: 2},
				bestBid:      bestLevel{price: 100, qty: 1, ok: true},
				bestAsk:      bestLevel{price: 101, qty: 1, ok: true},
				lastUpdateID: 20,
				synced:       true,
				bootstrap:    true,
			},
		},
	}

	delta := m.handleDepthUpdate([]byte(`{"e":"depthUpdate","E":2234,"s":"BTCUSDT","U":21,"u":22,"b":[["100.25","2.5"],["100","0"]],"a":[["101","0"],["100.75","1.5"]]}`))
	if delta.Symbol != "BTCUSDT" {
		t.Fatalf("expected symbol BTCUSDT, got %q", delta.Symbol)
	}
	if !delta.Bootstrap {
		t.Fatal("expected bootstrap delta after initial sync")
	}
	if len(delta.Bids) != 2 || len(delta.Asks) != 2 {
		t.Fatalf("expected changed levels to be preserved in delta, got bids=%d asks=%d", len(delta.Bids), len(delta.Asks))
	}

	book := m.books["BTCUSDT"]
	if book.bestBid.price != 100.25 || book.bestBid.qty != 2.5 {
		t.Fatalf("expected best bid 100.25/2.5, got %v/%v", book.bestBid.price, book.bestBid.qty)
	}
	if book.bestAsk.price != 100.75 || book.bestAsk.qty != 1.5 {
		t.Fatalf("expected best ask 100.75/1.5, got %v/%v", book.bestAsk.price, book.bestAsk.qty)
	}
	if book.bootstrap {
		t.Fatal("expected bootstrap flag to be cleared after first delta")
	}
	if book.lastUpdateID != 22 {
		t.Fatalf("expected last update id 22, got %d", book.lastUpdateID)
	}
}
