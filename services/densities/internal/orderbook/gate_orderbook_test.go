package orderbook

import "testing"

func TestGateSpotSnapshotAndDeltaMaintainBestLevels(t *testing.T) {
	m := &GateSpotManager{
		books: map[string]*gateSpotBook{
			"BTCUSDT": {
				bids: map[float64]float64{},
				asks: map[float64]float64{},
			},
		},
	}

	snapshot := m.handleDepthMessage([]byte(`{"channel":"spot.obu","result":{"t":1234,"full":true,"s":"ob.BTCUSDT.100","U":1,"u":10,"b":[["100","1"],["99","2"]],"a":[["101","1"],["102","2"]]}}`))
	if snapshot.Symbol != "BTCUSDT" || !snapshot.Bootstrap {
		t.Fatalf("expected bootstrap snapshot delta for BTCUSDT, got %+v", snapshot)
	}

	delta := m.handleDepthMessage([]byte(`{"channel":"spot.obu","result":{"t":2234,"full":false,"s":"ob.BTCUSDT.100","U":11,"u":11,"b":[["101","3"],["100","0"]],"a":[["101","0"],["100.5","4"]]}}`))
	if delta.Symbol != "BTCUSDT" {
		t.Fatalf("expected symbol BTCUSDT, got %q", delta.Symbol)
	}
	if delta.Bootstrap {
		t.Fatal("expected bootstrap flag to be cleared after snapshot")
	}
	if len(delta.Bids) != 2 || len(delta.Asks) != 2 {
		t.Fatalf("expected changed levels in delta, got bids=%d asks=%d", len(delta.Bids), len(delta.Asks))
	}

	book := m.books["BTCUSDT"]
	if book.bestBid.price != 101 || book.bestBid.qty != 3 {
		t.Fatalf("expected best bid 101/3, got %v/%v", book.bestBid.price, book.bestBid.qty)
	}
	if book.bestAsk.price != 100.5 || book.bestAsk.qty != 4 {
		t.Fatalf("expected best ask 100.5/4, got %v/%v", book.bestAsk.price, book.bestAsk.qty)
	}
}

func TestGateSpotDiscontinuityMarksBookUnsynced(t *testing.T) {
	m := &GateSpotManager{
		books: map[string]*gateSpotBook{
			"BTCUSDT": {
				bids: map[float64]float64{},
				asks: map[float64]float64{},
			},
		},
	}

	m.handleDepthMessage([]byte(`{"channel":"spot.obu","result":{"t":1234,"full":true,"s":"ob.BTCUSDT.100","U":1,"u":10,"b":[["100","1"]],"a":[["101","1"]]}}`))
	delta := m.handleDepthMessage([]byte(`{"channel":"spot.obu","result":{"t":2234,"full":false,"s":"ob.BTCUSDT.100","U":12,"u":12,"b":[["101","3"]],"a":[]}}`))
	if delta.Symbol != "" {
		t.Fatalf("expected no delta on discontinuity, got %+v", delta)
	}
	if m.books["BTCUSDT"].synced {
		t.Fatal("expected book to be marked unsynced after discontinuity")
	}
}

func TestGateFuturesSnapshotAndDeltaMaintainBestLevels(t *testing.T) {
	m := &GateFuturesManager{
		multipliers: map[string]float64{"BTCUSDT": 2},
		books: map[string]*gateFuturesBook{
			"BTCUSDT": {
				bids: map[float64]float64{},
				asks: map[float64]float64{},
			},
		},
	}

	snapshot := m.handleDepthMessage([]byte(`{"channel":"futures.obu","result":{"t":1234,"full":true,"s":"ob.BTCUSDT.100","U":1,"u":10,"b":[["100","1"],["99","2"]],"a":[["101","1"],["102","2"]]}}`))
	if snapshot.Symbol != "BTCUSDT" || !snapshot.Bootstrap {
		t.Fatalf("expected bootstrap snapshot delta for BTCUSDT, got %+v", snapshot)
	}

	delta := m.handleDepthMessage([]byte(`{"channel":"futures.obu","result":{"t":2234,"full":false,"s":"ob.BTCUSDT.100","U":11,"u":11,"b":[["100.25","2.5"],["100","0"]],"a":[["101","0"],["100.75","1.5"]]}}`))
	if delta.Symbol != "BTCUSDT" {
		t.Fatalf("expected symbol BTCUSDT, got %q", delta.Symbol)
	}
	if delta.Bootstrap {
		t.Fatal("expected bootstrap flag to be cleared after snapshot")
	}
	if len(delta.Bids) != 2 || len(delta.Asks) != 2 {
		t.Fatalf("expected changed levels in delta, got bids=%d asks=%d", len(delta.Bids), len(delta.Asks))
	}

	book := m.books["BTCUSDT"]
	if book.bestBid.price != 100.25 || book.bestBid.qty != 5 {
		t.Fatalf("expected best bid 100.25/5, got %v/%v", book.bestBid.price, book.bestBid.qty)
	}
	if book.bestAsk.price != 100.75 || book.bestAsk.qty != 3 {
		t.Fatalf("expected best ask 100.75/3, got %v/%v", book.bestAsk.price, book.bestAsk.qty)
	}
}

func TestGateFuturesDiscontinuityMarksBookUnsynced(t *testing.T) {
	m := &GateFuturesManager{
		multipliers: map[string]float64{"BTCUSDT": 2},
		books: map[string]*gateFuturesBook{
			"BTCUSDT": {
				bids: map[float64]float64{},
				asks: map[float64]float64{},
			},
		},
	}

	m.handleDepthMessage([]byte(`{"channel":"futures.obu","result":{"t":1234,"full":true,"s":"ob.BTCUSDT.100","U":1,"u":10,"b":[["100","1"]],"a":[["101","1"]]}}`))
	delta := m.handleDepthMessage([]byte(`{"channel":"futures.obu","result":{"t":2234,"full":false,"s":"ob.BTCUSDT.100","U":12,"u":12,"b":[["101","3"]],"a":[]}}`))
	if delta.Symbol != "" {
		t.Fatalf("expected no delta on discontinuity, got %+v", delta)
	}
	if m.books["BTCUSDT"].synced {
		t.Fatal("expected book to be marked unsynced after discontinuity")
	}
}
