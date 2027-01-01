package orderbook

import "testing"

func TestFindBestBidIgnoresNonPositiveLevels(t *testing.T) {
	best := findBestBid(map[float64]float64{
		100: 2,
		101: 0,
		99:  4,
	})

	if !best.ok {
		t.Fatal("expected best bid to be present")
	}
	if best.price != 100 {
		t.Fatalf("expected best bid price 100, got %v", best.price)
	}
	if best.qty != 2 {
		t.Fatalf("expected best bid qty 2, got %v", best.qty)
	}
}

func TestApplyBidUpdateMaintainsBestBid(t *testing.T) {
	levels := map[float64]float64{}
	best := bestLevel{}

	applyBidUpdate(levels, &best, 100, 1)
	if !best.ok || best.price != 100 || best.qty != 1 {
		t.Fatalf("expected best bid 100/1, got ok=%v price=%v qty=%v", best.ok, best.price, best.qty)
	}

	applyBidUpdate(levels, &best, 101, 2)
	if best.price != 101 || best.qty != 2 {
		t.Fatalf("expected best bid 101/2, got %v/%v", best.price, best.qty)
	}

	applyBidUpdate(levels, &best, 101, 3)
	if best.price != 101 || best.qty != 3 {
		t.Fatalf("expected updated best bid 101/3, got %v/%v", best.price, best.qty)
	}

	applyBidUpdate(levels, &best, 101, 0)
	if !best.ok || best.price != 100 || best.qty != 1 {
		t.Fatalf("expected fallback best bid 100/1, got ok=%v price=%v qty=%v", best.ok, best.price, best.qty)
	}

	applyBidUpdate(levels, &best, 100, 0)
	if best.ok {
		t.Fatalf("expected no best bid after deleting last level, got %+v", best)
	}
}

func TestApplyAskUpdateMaintainsBestAsk(t *testing.T) {
	levels := map[float64]float64{}
	best := bestLevel{}

	applyAskUpdate(levels, &best, 100, 1)
	if !best.ok || best.price != 100 || best.qty != 1 {
		t.Fatalf("expected best ask 100/1, got ok=%v price=%v qty=%v", best.ok, best.price, best.qty)
	}

	applyAskUpdate(levels, &best, 99, 2)
	if best.price != 99 || best.qty != 2 {
		t.Fatalf("expected best ask 99/2, got %v/%v", best.price, best.qty)
	}

	applyAskUpdate(levels, &best, 99, 3)
	if best.price != 99 || best.qty != 3 {
		t.Fatalf("expected updated best ask 99/3, got %v/%v", best.price, best.qty)
	}

	applyAskUpdate(levels, &best, 99, 0)
	if !best.ok || best.price != 100 || best.qty != 1 {
		t.Fatalf("expected fallback best ask 100/1, got ok=%v price=%v qty=%v", best.ok, best.price, best.qty)
	}

	applyAskUpdate(levels, &best, 100, 0)
	if best.ok {
		t.Fatalf("expected no best ask after deleting last level, got %+v", best)
	}
}
