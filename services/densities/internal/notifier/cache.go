package notifier

import (
	"sync"
	"time"

	"github.com/google/uuid"

	"warden/services/densities/internal/database"
)

type userSettings struct {
	UserID   uuid.UUID
	Mode     string
	Legacy   *database.LegacyDensitySettings
	V2       *database.V2DensitySettings
	Lifetime float64
	Telegram bool
	Since    float64
}

type Cache struct {
	mu     sync.RWMutex
	modes  map[uuid.UUID]string
	since  map[uuid.UUID]float64
	legacy map[uuid.UUID]database.LegacyDensitySettings
	v2     map[uuid.UUID]database.V2DensitySettings
	active []userSettings
}

func NewCache() *Cache {
	return &Cache{
		modes:  make(map[uuid.UUID]string),
		since:  make(map[uuid.UUID]float64),
		legacy: make(map[uuid.UUID]database.LegacyDensitySettings),
		v2:     make(map[uuid.UUID]database.V2DensitySettings),
	}
}

func (c *Cache) Load(modes map[uuid.UUID]string, legacy []database.LegacyDensitySettings, v2 []database.V2DensitySettings) {
	nextModes := make(map[uuid.UUID]string, len(modes))
	for id, m := range modes {
		nextModes[id] = m
	}
	nextLegacy := make(map[uuid.UUID]database.LegacyDensitySettings, len(legacy))
	for _, s := range legacy {
		nextLegacy[s.UserID] = s
	}
	nextV2 := make(map[uuid.UUID]database.V2DensitySettings, len(v2))
	for _, s := range v2 {
		nextV2[s.UserID] = s
	}
	c.mu.Lock()
	c.modes, c.legacy, c.v2 = nextModes, nextLegacy, nextV2
	c.since = make(map[uuid.UUID]float64)
	c.rebuildLocked()
	c.mu.Unlock()
}

func (c *Cache) SetMode(userID uuid.UUID, mode string, at time.Time) {
	c.mu.Lock()
	if c.modeOf(userID) != mode {
		c.since[userID] = float64(at.UnixNano()) / 1e9
	}
	c.modes[userID] = mode
	c.rebuildLocked()
	c.mu.Unlock()
}

type UserEntry struct {
	UserID uuid.UUID
	Mode   string
	Legacy *database.LegacyDensitySettings
	V2     *database.V2DensitySettings
}

func (c *Cache) SetUser(entry UserEntry, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.applyLocked(entry, float64(at.UnixNano())/1e9)
	c.rebuildLocked()
}

func (c *Cache) Reconcile(entries []UserEntry, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := float64(at.UnixNano()) / 1e9
	present := make(map[uuid.UUID]struct{}, len(entries))
	for _, e := range entries {
		present[e.UserID] = struct{}{}
		c.applyLocked(e, now)
	}
	for id := range c.legacy {
		if _, ok := present[id]; !ok {
			c.applyLocked(UserEntry{UserID: id}, now)
		}
	}
	for id := range c.v2 {
		if _, ok := present[id]; !ok {
			c.applyLocked(UserEntry{UserID: id}, now)
		}
	}
	for id := range c.modes {
		if _, ok := present[id]; !ok {
			c.applyLocked(UserEntry{UserID: id}, now)
		}
	}
	c.rebuildLocked()
}

func (c *Cache) applyLocked(e UserEntry, now float64) {
	prevMode := c.modeOf(e.UserID)
	if e.Mode == "" {
		delete(c.modes, e.UserID)
	} else {
		c.modes[e.UserID] = e.Mode
	}
	if e.Legacy == nil {
		delete(c.legacy, e.UserID)
	} else {
		if _, ok := c.legacy[e.UserID]; !ok {
			c.since[e.UserID] = now
		}
		c.legacy[e.UserID] = *e.Legacy
	}
	if e.V2 == nil {
		delete(c.v2, e.UserID)
	} else {
		if prev, ok := c.v2[e.UserID]; !ok || e.V2.MinSize < prev.MinSize {
			c.since[e.UserID] = now
		}
		c.v2[e.UserID] = *e.V2
	}
	if c.modeOf(e.UserID) != prevMode {
		c.since[e.UserID] = now
	}
}

func (c *Cache) modeOf(userID uuid.UUID) string {
	if m, ok := c.modes[userID]; ok {
		return m
	}
	return database.DensityModeLegacy
}

func (c *Cache) rebuildLocked() {
	active := make([]userSettings, 0, len(c.legacy)+len(c.v2))
	for id, s := range c.legacy {
		if c.modeOf(id) != database.DensityModeLegacy {
			continue
		}
		s := s
		active = append(active, userSettings{
			UserID: id, Mode: database.DensityModeLegacy, Legacy: &s,
			Lifetime: lifetimeSeconds(s.MinLifetimeSeconds), Telegram: s.TgEnabled, Since: c.since[id],
		})
	}
	for id, s := range c.v2 {
		if c.modeOf(id) != database.DensityModeV2 {
			continue
		}
		s := s
		active = append(active, userSettings{
			UserID: id, Mode: database.DensityModeV2, V2: &s,
			Lifetime: lifetimeSeconds(s.MinLifetimeSeconds), Telegram: s.TgEnabled, Since: c.since[id],
		})
	}
	c.active = active
}

func lifetimeSeconds(v int) float64 {
	if v < 0 {
		return 0
	}
	return float64(v)
}

func (c *Cache) ActiveModes() map[uuid.UUID]string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make(map[uuid.UUID]string, len(c.active))
	for _, u := range c.active {
		out[u.UserID] = u.Mode
	}
	return out
}

func (c *Cache) snapshot() []userSettings {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.active
}
