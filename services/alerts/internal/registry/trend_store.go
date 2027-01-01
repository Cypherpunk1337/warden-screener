package registry

import (
	"sync"

	"github.com/google/uuid"

	"warden/services/alerts/internal/database"
)

type TrendStore struct {
	mu    sync.RWMutex
	bySym map[SymbolKey][]database.TrendAlert
	byID  map[uuid.UUID]SymbolKey
}

func NewTrendStore() *TrendStore {
	return &TrendStore{
		bySym: make(map[SymbolKey][]database.TrendAlert),
		byID:  make(map[uuid.UUID]SymbolKey),
	}
}

func (s *TrendStore) Load(alerts []database.TrendAlert) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.bySym = make(map[SymbolKey][]database.TrendAlert, len(alerts))
	s.byID = make(map[uuid.UUID]SymbolKey, len(alerts))
	for _, a := range alerts {
		k := SymbolKey{a.Exchange, a.Market, a.Symbol}
		s.bySym[k] = append(s.bySym[k], a)
		s.byID[a.ID] = k
	}
}

func (s *TrendStore) Add(a database.TrendAlert) (firstForSymbol bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	k := SymbolKey{a.Exchange, a.Market, a.Symbol}
	first := len(s.bySym[k]) == 0
	s.bySym[k] = append(s.bySym[k], a)
	s.byID[a.ID] = k
	return first
}

func (s *TrendStore) Update(a database.TrendAlert) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	k, ok := s.byID[a.ID]
	if !ok {
		return false
	}
	list := s.bySym[k]
	for i, existing := range list {
		if existing.ID == a.ID {
			list[i] = a
			s.bySym[k] = list
			return true
		}
	}
	return false
}

func (s *TrendStore) Remove(id uuid.UUID) (key SymbolKey, existed, lastForSymbol bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	k, ok := s.byID[id]
	if !ok {
		return SymbolKey{}, false, false
	}
	delete(s.byID, id)

	list := s.bySym[k]
	for i, a := range list {
		if a.ID == id {
			s.bySym[k] = append(list[:i], list[i+1:]...)
			break
		}
	}
	if len(s.bySym[k]) == 0 {
		delete(s.bySym, k)
		return k, true, true
	}
	return k, true, false
}

func (s *TrendStore) GetBySymbol(exchange, market, symbol string) []database.TrendAlert {
	s.mu.RLock()
	defer s.mu.RUnlock()

	k := SymbolKey{exchange, market, symbol}
	src := s.bySym[k]
	if len(src) == 0 {
		return nil
	}
	out := make([]database.TrendAlert, len(src))
	copy(out, src)
	return out
}

func (s *TrendStore) SymbolsByExchange(exchange, market string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []string
	for k := range s.bySym {
		if k.Exchange == exchange && k.Market == market {
			out = append(out, k.Symbol)
		}
	}
	return out
}

func (s *TrendStore) HasSymbol(exchange, market, symbol string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.bySym[SymbolKey{exchange, market, symbol}]) > 0
}
