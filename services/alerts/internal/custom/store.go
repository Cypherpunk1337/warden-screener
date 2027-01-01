package custom

import (
	"sort"
	"sync"

	"github.com/google/uuid"

	"warden/services/alerts/internal/database"
)

type Rule struct {
	Alert      database.CustomAlert
	baseAssets map[string]struct{}
	excluded   map[string]struct{}
}

func newRule(a database.CustomAlert) *Rule {
	r := &Rule{Alert: a}
	if len(a.BaseAssets) > 0 {
		r.baseAssets = make(map[string]struct{}, len(a.BaseAssets))
		for _, s := range a.BaseAssets {
			r.baseAssets[s] = struct{}{}
		}
	}
	if len(a.ExcludedAssets) > 0 {
		r.excluded = make(map[string]struct{}, len(a.ExcludedAssets))
		for _, s := range a.ExcludedAssets {
			r.excluded[s] = struct{}{}
		}
	}
	return r
}

func (r *Rule) allows(baseAsset string) bool {
	if r.excluded == nil {
		return true
	}
	_, blocked := r.excluded[baseAsset]
	return !blocked
}

type marketIndex struct {
	wildcard    []*Rule
	byBaseAsset map[string][]*Rule
}

type Store struct {
	mu      sync.RWMutex
	byID    map[uuid.UUID]*Rule
	markets map[string]*marketIndex
}

func NewStore() *Store {
	return &Store{
		byID:    make(map[uuid.UUID]*Rule),
		markets: make(map[string]*marketIndex),
	}
}

func (s *Store) Load(alerts []database.CustomAlert) {
	s.mu.Lock()
	s.byID = make(map[uuid.UUID]*Rule, len(alerts))
	s.markets = make(map[string]*marketIndex)
	s.mu.Unlock()

	for _, a := range alerts {
		s.Upsert(a)
	}
}

func (s *Store) Upsert(a database.CustomAlert) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.removeLocked(a.ID)
	if !a.Enabled {
		return
	}

	rule := newRule(a)
	s.byID[a.ID] = rule

	for _, market := range a.Markets {
		idx := s.markets[market]
		if idx == nil {
			idx = &marketIndex{byBaseAsset: make(map[string][]*Rule)}
			s.markets[market] = idx
		}
		if rule.baseAssets == nil {
			idx.wildcard = append(idx.wildcard, rule)
			continue
		}
		for baseAsset := range rule.baseAssets {
			idx.byBaseAsset[baseAsset] = append(idx.byBaseAsset[baseAsset], rule)
		}
	}
}

func (s *Store) Remove(id uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeLocked(id)
}

func (s *Store) removeLocked(id uuid.UUID) {
	rule, ok := s.byID[id]
	if !ok {
		return
	}
	delete(s.byID, id)

	for _, market := range rule.Alert.Markets {
		idx := s.markets[market]
		if idx == nil {
			continue
		}
		idx.wildcard = dropRule(idx.wildcard, id)
		for baseAsset, rules := range idx.byBaseAsset {
			kept := dropRule(rules, id)
			if len(kept) == 0 {
				delete(idx.byBaseAsset, baseAsset)
				continue
			}
			idx.byBaseAsset[baseAsset] = kept
		}
		if len(idx.wildcard) == 0 && len(idx.byBaseAsset) == 0 {
			delete(s.markets, market)
		}
	}
}

func dropRule(rules []*Rule, id uuid.UUID) []*Rule {
	for i, r := range rules {
		if r.Alert.ID == id {
			return append(rules[:i], rules[i+1:]...)
		}
	}
	return rules
}

func (s *Store) Match(market, baseAsset string) []*Rule {
	s.mu.RLock()
	defer s.mu.RUnlock()

	idx := s.markets[market]
	if idx == nil {
		return nil
	}

	targeted := idx.byBaseAsset[baseAsset]

	out := make([]*Rule, 0, len(idx.wildcard)+len(targeted))
	for _, rule := range idx.wildcard {
		if rule.allows(baseAsset) {
			out = append(out, rule)
		}
	}
	for _, rule := range targeted {
		if rule.allows(baseAsset) {
			out = append(out, rule)
		}
	}
	return out
}

func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.byID)
}

func (s *Store) Demand() map[string][]string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	sets := make(map[string]map[string]struct{})
	for _, rule := range s.byID {
		for _, market := range rule.Alert.Markets {
			set, ok := sets[market]
			if !ok {
				set = make(map[string]struct{})
				sets[market] = set
			}
			for _, condition := range rule.Alert.Conditions {
				if condition.Window != "" {
					set[condition.Window] = struct{}{}
				}
			}
		}
	}

	demand := make(map[string][]string, len(sets))
	for market, set := range sets {
		windows := make([]string, 0, len(set))
		for window := range set {
			windows = append(windows, window)
		}
		sort.Strings(windows)
		demand[market] = windows
	}
	return demand
}
