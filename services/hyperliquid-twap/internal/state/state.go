package state

import (
	"sync"
	"time"
)

type ActiveTWAP struct {
	TwapID              int64
	Hash                string
	User                string
	AssetID             int
	Coin                string
	MarketType          string
	Side                string
	Sz                  float64
	Minutes             int
	Randomize           bool
	ReduceOnly          bool
	StartedAt           time.Time
	ExecutedSz          float64
	ExecutedNtl         float64
	TotalNtlAtDetect    float64
	PublishedMilestones map[int]bool
	DetectedAt          time.Time
	LastSeenAt          time.Time
}

type PendingTWAP struct {
	Hash             string
	User             string
	AssetID          int
	Coin             string
	MarketType       string
	Side             string
	HypurrStartMs    int64
	Sz               float64
	Minutes          int
	Randomize        bool
	ReduceOnly       bool
	Block            int64
	DetectedAt       time.Time
	LastSeenAt       time.Time
	TotalNtlAtDetect float64
}

type Store struct {
	mu               sync.RWMutex
	active           map[int64]*ActiveTWAP
	pending          map[string]*PendingTWAP
	finalized        map[string]time.Time
	finalizedTwapIDs map[int64]time.Time
}

func New() *Store {
	return &Store{
		active:           make(map[int64]*ActiveTWAP),
		pending:          make(map[string]*PendingTWAP),
		finalized:        make(map[string]time.Time),
		finalizedTwapIDs: make(map[int64]time.Time),
	}
}

func (s *Store) MarkFinalized(hash string, twapID int64, t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if hash != "" {
		s.finalized[hash] = t
	}
	if twapID != 0 {
		s.finalizedTwapIDs[twapID] = t
	}
}

func (s *Store) IsFinalized(hash string) bool {
	if hash == "" {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.finalized[hash]
	return ok
}

func (s *Store) IsTwapIDFinalized(twapID int64) bool {
	if twapID == 0 {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.finalizedTwapIDs[twapID]
	return ok
}

func (s *Store) PruneFinalizedBefore(t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, when := range s.finalized {
		if when.Before(t) {
			delete(s.finalized, h)
		}
	}
	for id, when := range s.finalizedTwapIDs {
		if when.Before(t) {
			delete(s.finalizedTwapIDs, id)
		}
	}
}

func (s *Store) UpsertPending(p *PendingTWAP) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending[p.Hash] = p
}

func (s *Store) GetPending(hash string) (*PendingTWAP, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.pending[hash]
	return p, ok
}

func (s *Store) RemovePending(hash string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.pending, hash)
}

func (s *Store) PendingSnapshot() []*PendingTWAP {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*PendingTWAP, 0, len(s.pending))
	for _, p := range s.pending {
		out = append(out, p)
	}
	return out
}

func (s *Store) UpsertActive(a *ActiveTWAP) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.finalizedTwapIDs[a.TwapID]; ok {
		return false
	}
	if a.PublishedMilestones == nil {
		a.PublishedMilestones = make(map[int]bool)
	}
	s.active[a.TwapID] = a
	return true
}

func (s *Store) InsertIfAbsent(a *ActiveTWAP) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.finalizedTwapIDs[a.TwapID]; ok {
		return false
	}
	if _, ok := s.active[a.TwapID]; ok {
		return false
	}
	if a.PublishedMilestones == nil {
		a.PublishedMilestones = make(map[int]bool)
	}
	s.active[a.TwapID] = a
	return true
}

func (s *Store) GetActive(twapID int64) (*ActiveTWAP, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.active[twapID]
	return a, ok
}

func (s *Store) RemoveActive(twapID int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.active[twapID]; !ok {
		return false
	}
	delete(s.active, twapID)
	return true
}

func (s *Store) ActiveSnapshot() []*ActiveTWAP {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*ActiveTWAP, 0, len(s.active))
	for _, a := range s.active {
		out = append(out, a)
	}
	return out
}

func (s *Store) ActiveByHash(hash string) (*ActiveTWAP, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.active {
		if a.Hash == hash {
			return a, true
		}
	}
	return nil, false
}

func (s *Store) UpdateProgress(twapID int64, executedSz, executedNtl float64, lastSeen time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.active[twapID]
	if !ok {
		return
	}
	a.ExecutedSz = executedSz
	a.ExecutedNtl = executedNtl
	a.LastSeenAt = lastSeen
}

func (s *Store) MarkLastSeen(twapID int64, t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a, ok := s.active[twapID]; ok {
		a.LastSeenAt = t
	}
}

func (s *Store) MarkPendingLastSeen(hash string, t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.pending[hash]; ok {
		p.LastSeenAt = t
	}
}

func (s *Store) MarkMilestone(twapID int64, milestone int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.active[twapID]
	if !ok {
		return
	}
	if a.PublishedMilestones == nil {
		a.PublishedMilestones = make(map[int]bool)
	}
	a.PublishedMilestones[milestone] = true
}
