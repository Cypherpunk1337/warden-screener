package symbols

import "sync"

type Symbol struct {
	Symbol     string
	BaseAsset  string
	Status     string
	Multiplier float64
}

type Store struct {
	mu      sync.RWMutex
	symbols map[string]Symbol
}

func NewStore() *Store {
	return &Store{
		symbols: make(map[string]Symbol),
	}
}

func (s *Store) Set(symbols []Symbol) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sym := range symbols {
		s.symbols[sym.Symbol] = sym
	}
}

func (s *Store) Get(symbol string) (Symbol, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sym, ok := s.symbols[symbol]
	return sym, ok
}

func (s *Store) GetTrading() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []string
	for _, sym := range s.symbols {
		if sym.Status == "TRADING" || sym.Status == "Trading" || sym.Status == "live" || sym.Status == "trading" || sym.Status == "tradable" {
			result = append(result, sym.Symbol)
		}
	}
	return result
}

func (s *Store) BaseAsset(symbol string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.symbols[symbol].BaseAsset
}

func (s *Store) Multiplier(symbol string) float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sym, ok := s.symbols[symbol]
	if !ok || sym.Multiplier <= 0 {
		return 0
	}
	return sym.Multiplier
}

func (s *Store) Update(sym Symbol) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.symbols[sym.Symbol] = sym
}

func (s *Store) Remove(symbol string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.symbols, symbol)
}
