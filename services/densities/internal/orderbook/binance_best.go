package orderbook

type bestLevel struct {
	price float64
	qty   float64
	ok    bool
}

func findBestBid(levels map[float64]float64) bestLevel {
	var best bestLevel
	for price, qty := range levels {
		if qty <= 0 {
			continue
		}
		if !best.ok || price > best.price {
			best = bestLevel{price: price, qty: qty, ok: true}
		}
	}
	return best
}

func findBestAsk(levels map[float64]float64) bestLevel {
	var best bestLevel
	for price, qty := range levels {
		if qty <= 0 {
			continue
		}
		if !best.ok || price < best.price {
			best = bestLevel{price: price, qty: qty, ok: true}
		}
	}
	return best
}

func applyBidUpdate(levels map[float64]float64, best *bestLevel, price, qty float64) {
	if qty == 0 {
		delete(levels, price)
		if best.ok && price == best.price {
			*best = findBestBid(levels)
		}
		return
	}

	levels[price] = qty
	if !best.ok || price > best.price {
		*best = bestLevel{price: price, qty: qty, ok: true}
		return
	}
	if price == best.price {
		best.qty = qty
	}
}

func applyAskUpdate(levels map[float64]float64, best *bestLevel, price, qty float64) {
	if qty == 0 {
		delete(levels, price)
		if best.ok && price == best.price {
			*best = findBestAsk(levels)
		}
		return
	}

	levels[price] = qty
	if !best.ok || price < best.price {
		*best = bestLevel{price: price, qty: qty, ok: true}
		return
	}
	if price == best.price {
		best.qty = qty
	}
}
