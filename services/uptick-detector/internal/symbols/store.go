package symbols

import "sync"

type Symbol struct {
	Symbol     string
	BaseAsset  string
	Status     string
	TickSize   float64
	Multiplier float64
}

type Store struct {
	mu            sync.RWMutex
	tradingStatus string
	symbols       map[string]Symbol
}

func NewStore(tradingStatus string) *Store {
	return &Store{
		tradingStatus: tradingStatus,
		symbols:       make(map[string]Symbol),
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
		if sym.Status == s.tradingStatus {
			result = append(result, sym.Symbol)
		}
	}
	return result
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
