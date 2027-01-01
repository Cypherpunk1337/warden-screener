package orderbook

import "testing"

func TestBitgetSpotSnapshotAndDeltaMaintainBestLevels(t *testing.T) {
	m := &BitgetSpotManager{
		books: map[string]*bitgetSpotBook{
			"BTCUSDT": {
				bids: map[float64]float64{},
				asks: map[float64]float64{},
			},
		},
	}

	snapshot := m.handleDepthMessage([]byte(`{"action":"snapshot","arg":{"instType":"SPOT","channel":"books","instId":"BTCUSDT"},"data":[{"bids":[["100","1"],["99","2"]],"asks":[["101","1"],["102","2"]],"ts":"1234"}]}`))
	if snapshot.Symbol != "BTCUSDT" || !snapshot.Bootstrap {
		t.Fatalf("expected bootstrap snapshot delta for BTCUSDT, got %+v", snapshot)
	}

	delta := m.handleDepthMessage([]byte(`{"action":"update","arg":{"instType":"SPOT","channel":"books","instId":"BTCUSDT"},"data":[{"bids":[["101","3"],["100","0"]],"asks":[["101","0"],["100.5","4"]],"ts":"2234"}]}`))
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

func TestBitgetFuturesSnapshotAndDeltaMaintainBestLevels(t *testing.T) {
	m := &BitgetFuturesManager{
		books: map[string]*bitgetFuturesBook{
			"BTCUSDT": {
				bids: map[float64]float64{},
				asks: map[float64]float64{},
			},
		},
	}

	snapshot := m.handleDepthMessage([]byte(`{"action":"snapshot","arg":{"instType":"USDT-FUTURES","channel":"books","instId":"BTCUSDT"},"data":[{"bids":[["100","1"],["99","2"]],"asks":[["101","1"],["102","2"]],"ts":"1234"}]}`))
	if snapshot.Symbol != "BTCUSDT" || !snapshot.Bootstrap {
		t.Fatalf("expected bootstrap snapshot delta for BTCUSDT, got %+v", snapshot)
	}

	delta := m.handleDepthMessage([]byte(`{"action":"update","arg":{"instType":"USDT-FUTURES","channel":"books","instId":"BTCUSDT"},"data":[{"bids":[["100.25","2.5"],["100","0"]],"asks":[["101","0"],["100.75","1.5"]],"ts":"2234"}]}`))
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
	if book.bestBid.price != 100.25 || book.bestBid.qty != 2.5 {
		t.Fatalf("expected best bid 100.25/2.5, got %v/%v", book.bestBid.price, book.bestBid.qty)
	}
	if book.bestAsk.price != 100.75 || book.bestAsk.qty != 1.5 {
		t.Fatalf("expected best ask 100.75/1.5, got %v/%v", book.bestAsk.price, book.bestAsk.qty)
	}
}
