package main

import (
	"math/rand"
	"sync"
	"testing"

	"warden/services/metrics/internal/window"
)

func referenceExtras(
	pendingMu *sync.Mutex,
	pending map[string]*tickerPending,
	calcsMu *sync.Mutex,
	calcs map[string]*symbolCalcs,
	funding *fundingStore,
	referenceSymbol string,
) func(string) window.SymbolExtras {
	return func(symbol string) window.SymbolExtras {
		var extras window.SymbolExtras

		pendingMu.Lock()
		if p := pending[symbol]; p != nil {
			if p.volume24hUSDT > 0 {
				v := p.volume24hUSDT
				extras.Volume24hUSDT = &v
			}
			c := p.change24hPct
			extras.Change24hPct = &c
		}
		pendingMu.Unlock()

		calcsMu.Lock()
		if sc := calcs[symbol]; sc != nil {
			extras.NATR = sc.natr.NATR()
			extras.NATR1m30 = sc.natr1m30.NATR()
			extras.NATR5m14 = sc.natr5m14.NATR()
			if symbol != referenceSymbol {
				extras.Correlation = sc.correlation.Compute()
			}
		}
		calcsMu.Unlock()

		extras.FundingRate = funding.get(symbol)
		return extras
	}
}

func applyCandle(calcs map[string]*symbolCalcs, referenceSymbol string, ev candleEvent) {
	if ev.Symbol == referenceSymbol {
		for sym, sc := range calcs {
			if sym != referenceSymbol {
				sc.correlation.PushReference(ev.CloseTime, ev.Close)
				sc.version++
			}
		}
	}
	sc, ok := calcs[ev.Symbol]
	if !ok {
		return
	}
	sc.natr.Push(ev.High, ev.Low, ev.Close)
	sc.natr1m30.Push(ev.High, ev.Low, ev.Close)
	if h, l, closePrice, closed := sc.bar5m.add(ev.OpenTime, ev.High, ev.Low, ev.Close); closed {
		sc.natr5m14.Push(h, l, closePrice)
	}
	sc.range5m.Push(ev.CloseTime, ev.High, ev.Low, ev.Close)
	if ev.Symbol != referenceSymbol {
		sc.correlation.PushSymbol(ev.CloseTime, ev.Close)
	}
	sc.version++
}

func samePtr(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func TestExtrasCacheMatchesReference(t *testing.T) {
	const referenceSymbol = "BTCUSDT"
	r := rand.New(rand.NewSource(3))

	names := []string{referenceSymbol}
	for i := 0; i < 40; i++ {
		names = append(names, string(rune('A'+i%26))+string(rune('a'+i/26))+"USDT")
	}

	calcs := make(map[string]*symbolCalcs)
	for _, n := range names {
		calcs[n] = newSymbolCalcs()
	}

	pending := make(map[string]*tickerPending)
	for i, n := range names {
		if i%3 != 0 {
			tc := int64(i * 7)
			pending[n] = &tickerPending{volume24hUSDT: float64(i) * 1234.5, change24hPct: float64(i) - 20, tradeCount24h: &tc}
		}
	}

	funding := newFundingStore()
	for i, n := range names {
		if i%4 == 0 {
			funding.set(n, float64(i)/1000)
		}
	}

	var pendingMu, calcsMu sync.Mutex
	cached := extrasLookup(&pendingMu, pending, &calcsMu, calcs, funding, referenceSymbol)
	reference := referenceExtras(&pendingMu, pending, &calcsMu, calcs, funding, referenceSymbol)

	closeTime := int64(1757500000000)
	compared := 0

	for step := 0; step < 600; step++ {
		closeTime += 60000
		sym := names[r.Intn(len(names))]
		if step%9 == 0 {
			sym = referenceSymbol
		}
		low := 100 + r.Float64()*10
		high := low + r.Float64()*5
		calcsMu.Lock()
		applyCandle(calcs, referenceSymbol, candleEvent{
			Symbol: sym, Interval: "1m", OpenTime: closeTime - 59999, CloseTime: closeTime,
			High: high, Low: low, Close: low + (high-low)*r.Float64(),
		})
		calcsMu.Unlock()

		if step%37 == 5 {
			victim := names[1+r.Intn(len(names)-1)]
			calcsMu.Lock()
			delete(calcs, victim)
			calcsMu.Unlock()
		}
		if step%37 == 11 {
			reborn := names[1+r.Intn(len(names)-1)]
			calcsMu.Lock()
			calcs[reborn] = newSymbolCalcs()
			calcsMu.Unlock()
		}

		for _, n := range names {
			got := cached(n)
			want := reference(n)
			if !samePtr(got.NATR, want.NATR) || !samePtr(got.NATR1m30, want.NATR1m30) ||
				!samePtr(got.NATR5m14, want.NATR5m14) || !samePtr(got.Correlation, want.Correlation) ||
				!samePtr(got.Volume24hUSDT, want.Volume24hUSDT) || !samePtr(got.Change24hPct, want.Change24hPct) ||
				!samePtr(got.FundingRate, want.FundingRate) {
				t.Fatalf("step %d symbol %s: got %+v want %+v", step, n, got, want)
			}
			compared++
		}
	}
	t.Logf("сравнено вызовов: %d", compared)
}

func benchExtras(b *testing.B, useCache bool) {
	const referenceSymbol = "BTCUSDT"
	const n = 676
	names := make([]string, 0, n)
	names = append(names, referenceSymbol)
	for i := 1; i < n; i++ {
		names = append(names, string(rune('A'+i%26))+string(rune('a'+(i/26)%26))+string(rune('0'+(i/676)%10))+"USDT")
	}

	calcs := make(map[string]*symbolCalcs, n)
	pending := make(map[string]*tickerPending, n)
	funding := newFundingStore()
	closeTime := int64(1757500000000)
	for i, name := range names {
		sc := newSymbolCalcs()
		for k := 0; k < 40; k++ {
			ct := closeTime + int64(k)*60000
			low := 100 + float64(k%7)
			sc.natr.Push(low+3, low, low+1)
			sc.natr1m30.Push(low+3, low, low+1)
			sc.natr5m14.Push(low+3, low, low+1)
			sc.correlation.PushSymbol(ct, low+1)
			sc.correlation.PushReference(ct, low*2)
		}
		calcs[name] = sc
		tc := int64(i)
		pending[name] = &tickerPending{volume24hUSDT: float64(i) * 999, change24hPct: float64(i%40) - 20, tradeCount24h: &tc}
		funding.set(name, float64(i)/10000)
	}

	var pendingMu, calcsMu sync.Mutex
	var fn func(string) window.SymbolExtras
	if useCache {
		fn = extrasLookup(&pendingMu, pending, &calcsMu, calcs, funding, referenceSymbol)
	} else {
		fn = referenceExtras(&pendingMu, pending, &calcsMu, calcs, funding, referenceSymbol)
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		for _, name := range names {
			e := fn(name)
			_ = e
		}
	}
}

func BenchmarkExtrasReference(b *testing.B) { benchExtras(b, false) }
func BenchmarkExtrasCached(b *testing.B)    { benchExtras(b, true) }
