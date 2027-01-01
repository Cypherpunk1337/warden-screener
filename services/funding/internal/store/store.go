package store

import (
	"sync"
	"time"
)

type State struct {
	Symbol          string
	BaseAsset       string
	Rate            float64
	NextFundingTime int64
	UpdatedAt       time.Time

	lastPublishedRate            float64
	lastPublishedNextFundingTime int64
	lastPublishedAt              time.Time
}

type Store struct {
	mu sync.RWMutex
	m  map[string]State
}

func New() *Store {
	return &Store{m: make(map[string]State)}
}

func (s *Store) Update(symbol, baseAsset string, rate float64, nextFundingTime int64, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.m[symbol]
	cur.Symbol = symbol
	cur.BaseAsset = baseAsset
	cur.Rate = rate
	cur.NextFundingTime = nextFundingTime
	cur.UpdatedAt = now
	s.m[symbol] = cur
}

func (s *Store) Get(symbol string) (State, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.m[symbol]
	return v, ok
}

func (s *Store) Snapshot() []State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]State, 0, len(s.m))
	for _, v := range s.m {
		result = append(result, v)
	}
	return result
}

func (s *Store) Remove(symbol string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, symbol)
}

func (s *Store) CollectChangedAndMarkPublished(now time.Time) []State {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]State, 0)
	for sym, v := range s.m {
		if v.Rate == v.lastPublishedRate && v.NextFundingTime == v.lastPublishedNextFundingTime {
			continue
		}
		v.lastPublishedRate = v.Rate
		v.lastPublishedNextFundingTime = v.NextFundingTime
		v.lastPublishedAt = now
		s.m[sym] = v
		out = append(out, v)
	}
	return out
}
