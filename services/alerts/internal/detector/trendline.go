package detector

import (
	"sync"

	"github.com/google/uuid"

	"warden/services/alerts/internal/database"
	"warden/services/alerts/internal/registry"
)

const (
	sideUnknown = 0
	sideBelow   = -1
	sideAbove   = 1
)

type Trendline struct {
	store *registry.TrendStore

	mu       sync.Mutex
	lastSide map[uuid.UUID]int
}

type TrendTrigger struct {
	Alert     database.TrendAlert
	LineValue float64
}

func NewTrendline(store *registry.TrendStore) *Trendline {
	return &Trendline{
		store:    store,
		lastSide: make(map[uuid.UUID]int),
	}
}

func (t *Trendline) OnTick(exchange, market, symbol string, price float64, tNow int64) []TrendTrigger {
	alerts := t.store.GetBySymbol(exchange, market, symbol)
	if len(alerts) == 0 {
		return nil
	}

	var triggered []TrendTrigger

	t.mu.Lock()
	defer t.mu.Unlock()

	for _, a := range alerts {
		tMax := a.T2
		if a.T1 > tMax {
			tMax = a.T1
		}
		if tNow < tMax {
			continue
		}

		dt := float64(a.T2 - a.T1)
		if dt == 0 {
			continue
		}
		slope := (a.P2 - a.P1) / dt
		intercept := a.P1 - slope*float64(a.T1)
		lineNow := slope*float64(tNow) + intercept

		var currSide int
		switch {
		case price > lineNow:
			currSide = sideAbove
		case price < lineNow:
			currSide = sideBelow
		default:
			continue
		}

		prev, ok := t.lastSide[a.ID]
		t.lastSide[a.ID] = currSide

		if !ok || prev == sideUnknown {
			continue
		}
		if prev == currSide {
			continue
		}
		if !directionMatches(a.Direction, prev, currSide) {
			continue
		}

		triggered = append(triggered, TrendTrigger{Alert: a, LineValue: lineNow})
	}

	return triggered
}

func (t *Trendline) Forget(alertID uuid.UUID) {
	t.mu.Lock()
	delete(t.lastSide, alertID)
	t.mu.Unlock()
}

func directionMatches(direction string, prev, curr int) bool {
	switch direction {
	case database.TrendDirectionCrossUp:
		return prev == sideBelow && curr == sideAbove
	case database.TrendDirectionCrossDown:
		return prev == sideAbove && curr == sideBelow
	}
	return false
}
