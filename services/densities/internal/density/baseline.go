package density

import "warden/services/densities/internal/orderbook"

func ComputeAvgLevel(view orderbook.BookView, rangePercent, dustFraction float64) (float64, bool) {
	if !view.HasBestBid || !view.HasBestAsk || rangePercent <= 0 {
		return 0, false
	}
	mid := (view.BestBid.Price + view.BestAsk.Price) / 2
	if mid <= 0 {
		return 0, false
	}
	lo := mid * (1 - rangePercent/100)
	hi := mid * (1 + rangePercent/100)
	bid, okBid := sideAvgLevel(view.BidLevels, lo, mid, dustFraction)
	ask, okAsk := sideAvgLevel(view.AskLevels, mid, hi, dustFraction)
	if !okBid || !okAsk {
		return 0, false
	}
	return (bid + ask) / 2, true
}

func sideAvgLevel(levels map[float64]float64, lo, hi, dustFraction float64) (float64, bool) {
	sum := 0.0
	for price, qty := range levels {
		if qty <= 0 || price < lo || price > hi {
			continue
		}
		sum += price * qty
	}
	if sum <= 0 {
		return 0, false
	}
	cut := sum * dustFraction
	total := 0.0
	count := 0
	for price, qty := range levels {
		if qty <= 0 || price < lo || price > hi {
			continue
		}
		notional := price * qty
		if notional < cut {
			continue
		}
		total += notional
		count++
	}
	if count == 0 {
		return 0, false
	}
	return total / float64(count), true
}
