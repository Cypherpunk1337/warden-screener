package detector

import (
	"sync"

	"warden/services/alerts/internal/database"
	"warden/services/alerts/internal/registry"
)

type Crossing struct {
	store *registry.Store

	mu   sync.Mutex
	prev map[registry.SymbolKey]float64
}

func NewCrossing(store *registry.Store) *Crossing {
	return &Crossing{
		store: store,
		prev:  make(map[registry.SymbolKey]float64),
	}
}

func (c *Crossing) OnTick(exchange, market, symbol string, price float64) []database.Alert {
	key := registry.SymbolKey{Exchange: exchange, Market: market, Symbol: symbol}

	c.mu.Lock()
	prev, hasPrev := c.prev[key]
	c.prev[key] = price
	c.mu.Unlock()

	if !hasPrev {
		return nil
	}

	alerts := c.store.GetBySymbol(exchange, market, symbol)
	if len(alerts) == 0 {
		return nil
	}

	var triggered []database.Alert
	for _, a := range alerts {
		if crossed(prev, price, a.Price) {
			triggered = append(triggered, a)
		}
	}
	return triggered
}

func (c *Crossing) ForgetSymbol(exchange, market, symbol string) {
	key := registry.SymbolKey{Exchange: exchange, Market: market, Symbol: symbol}
	c.mu.Lock()
	delete(c.prev, key)
	c.mu.Unlock()
}

func (c *Crossing) SeedPrice(exchange, market, symbol string, price float64) {
	key := registry.SymbolKey{Exchange: exchange, Market: market, Symbol: symbol}
	c.mu.Lock()
	c.prev[key] = price
	c.mu.Unlock()
}

func crossed(prev, next, level float64) bool {
	return (prev < level && next >= level) || (prev > level && next <= level)
}
