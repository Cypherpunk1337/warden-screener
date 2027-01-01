package notifier

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	"warden/services/densities/internal/database"
)

const (
	subjectAppearedAll    = "density.appeared.>"
	subjectUpdatedAll     = "density.updated.>"
	subjectDisappearedAll = "density.disappeared.>"
	subjectApproachAll    = "density.approach.>"
	subjectErosionAll     = "density.erosion.>"
	subjectNotifyPrefix   = "densitynotify."
)

type Notification struct {
	UserID          string  `json:"user_id"`
	Mode            string  `json:"mode"`
	Kind            string  `json:"kind"`
	Exchange        string  `json:"exchange"`
	MarketType      string  `json:"market_type"`
	Symbol          string  `json:"symbol"`
	BaseAsset       string  `json:"base_asset"`
	Side            string  `json:"side"`
	Price           float64 `json:"price"`
	VolumeUSDT      float64 `json:"volume_usdt"`
	DistancePercent float64 `json:"distance_percent"`
	Tier            string  `json:"tier,omitempty"`
	Multiplier      float64 `json:"multiplier,omitempty"`
	Telegram        bool    `json:"telegram"`
	Cluster         bool    `json:"cluster,omitempty"`
	PriceFrom       float64 `json:"price_from,omitempty"`
	PriceTo         float64 `json:"price_to,omitempty"`
	LevelsCount     int     `json:"levels_count,omitempty"`
}

type aliveDensity struct {
	ev       event
	notified map[uuid.UUID]struct{}
}

type Notifier struct {
	nc    *nats.Conn
	cache *Cache
	now   func() time.Time

	mu       sync.Mutex
	alive    map[string]*aliveDensity
	clusters map[string]map[string]*aliveDensity
}

func NewNotifier(nc *nats.Conn, cache *Cache) *Notifier {
	return &Notifier{
		nc:       nc,
		cache:    cache,
		now:      time.Now,
		alive:    make(map[string]*aliveDensity),
		clusters: make(map[string]map[string]*aliveDensity),
	}
}

func sideKey(ev event) string {
	return ev.Exchange + ":" + ev.MarketType + ":" + ev.Symbol + ":" + ev.Side
}

func (n *Notifier) putLocked(key string, entry *aliveDensity) {
	n.alive[key] = entry
	if entry.ev.Kind != "cluster" {
		return
	}
	group := sideKey(entry.ev)
	bucket := n.clusters[group]
	if bucket == nil {
		bucket = make(map[string]*aliveDensity)
		n.clusters[group] = bucket
	}
	bucket[key] = entry
}

func (n *Notifier) removeLocked(key string) {
	entry, ok := n.alive[key]
	if !ok {
		return
	}
	delete(n.alive, key)
	if entry.ev.Kind != "cluster" {
		return
	}
	group := sideKey(entry.ev)
	delete(n.clusters[group], key)
	if len(n.clusters[group]) == 0 {
		delete(n.clusters, group)
	}
}

func densityKey(ev event) string {
	if ev.Kind == "cluster" {
		return "cluster:" + ev.ClusterID
	}
	return ev.Exchange + ":" + ev.MarketType + ":" + ev.Symbol + ":" + ev.Side + ":" + strconv.FormatFloat(ev.Price, 'f', -1, 64)
}

func ageSeconds(ev event, now time.Time) float64 {
	if ev.Crossed1xAt <= 0 {
		return 0
	}
	return float64(now.UnixNano())/1e9 - ev.Crossed1xAt
}

func (n *Notifier) Subscribe() ([]*nats.Subscription, error) {
	handlers := []struct {
		subject string
		handler nats.MsgHandler
	}{
		{subjectAppearedAll, n.handleAppeared},
		{subjectUpdatedAll, n.handleUpdated},
		{subjectDisappearedAll, n.handleDisappeared},
		{subjectApproachAll, func(msg *nats.Msg) { n.handleSignal(msg, "approach") }},
		{subjectErosionAll, func(msg *nats.Msg) { n.handleSignal(msg, "erosion") }},
	}

	var subs []*nats.Subscription
	for _, h := range handlers {
		sub, err := n.nc.Subscribe(h.subject, h.handler)
		if err != nil {
			for _, existing := range subs {
				existing.Unsubscribe()
			}
			return nil, fmt.Errorf("subscribe %s: %w", h.subject, err)
		}
		slog.Info("density notifier subscribed", "subject", h.subject)
		subs = append(subs, sub)
	}
	return subs, nil
}

func (n *Notifier) Run(ctx context.Context, tick time.Duration) {
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n.flushMatured()
		}
	}
}

func decodeEvent(msg *nats.Msg) (event, bool) {
	var ev event
	if err := json.Unmarshal(msg.Data, &ev); err != nil {
		slog.Warn("density notify: unmarshal failed", "subject", msg.Subject, "error", err)
		return event{}, false
	}
	return ev, ev.VolumeUSDT > 0
}

func (n *Notifier) handleAppeared(msg *nats.Msg) {
	ev, ok := decodeEvent(msg)
	if !ok {
		return
	}
	key := densityKey(ev)
	n.mu.Lock()
	n.removeLocked(key)
	n.putLocked(key, &aliveDensity{ev: ev, notified: make(map[uuid.UUID]struct{})})
	n.mu.Unlock()
}

func (n *Notifier) handleUpdated(msg *nats.Msg) {
	ev, ok := decodeEvent(msg)
	if !ok {
		return
	}
	key := densityKey(ev)
	n.mu.Lock()
	defer n.mu.Unlock()
	if existing, found := n.alive[key]; found {
		n.removeLocked(key)
		existing.ev = ev
		n.putLocked(key, existing)
		return
	}
	entry := &aliveDensity{ev: ev, notified: make(map[uuid.UUID]struct{})}
	age := ageSeconds(ev, n.now())
	for _, u := range n.cache.snapshot() {
		if age >= u.Lifetime {
			entry.notified[u.UserID] = struct{}{}
		}
	}
	n.putLocked(key, entry)
}

func (n *Notifier) coveredByClusterLocked(ev event) bool {
	if ev.Kind == "cluster" {
		return false
	}
	for _, entry := range n.clusters[sideKey(ev)] {
		c := entry.ev
		if ev.Price >= c.PriceFrom && ev.Price <= c.PriceTo {
			return true
		}
	}
	return false
}

func (n *Notifier) handleDisappeared(msg *nats.Msg) {
	var ev event
	if err := json.Unmarshal(msg.Data, &ev); err != nil {
		return
	}
	n.mu.Lock()
	n.removeLocked(densityKey(ev))
	n.mu.Unlock()
}

type maturedNotification struct {
	ev   event
	u    userSettings
	tier string
	mult float64
}

func (n *Notifier) flushMatured() {
	for _, p := range n.collectMatured() {
		n.emit("appeared", p.ev, p.u, p.tier, p.mult)
	}
}

func (n *Notifier) collectMatured() []maturedNotification {
	now := n.now()
	users := n.cache.snapshot()
	var out []maturedNotification

	n.mu.Lock()
	for _, entry := range n.alive {
		legacyReady, v2Ready := inLegacy(entry.ev), inV2(entry.ev)
		if !legacyReady && !v2Ready {
			continue
		}
		age := ageSeconds(entry.ev, now)
		exchangeKey := entry.ev.Exchange + ":" + entry.ev.MarketType
		coveredKnown, covered := false, false
		for _, u := range users {
			if u.Mode == database.DensityModeV2 {
				if !v2Ready || entry.ev.VolumeUSDT < u.V2.MinSize {
					continue
				}
			} else if !legacyReady {
				continue
			}
			if age < u.Lifetime {
				continue
			}
			if _, done := entry.notified[u.UserID]; done {
				continue
			}
			entry.notified[u.UserID] = struct{}{}
			if entry.ev.Crossed1xAt+u.Lifetime < u.Since {
				continue
			}
			if u.Mode == database.DensityModeV2 {
				if !coveredKnown {
					covered, coveredKnown = n.coveredByClusterLocked(entry.ev), true
				}
				if covered {
					continue
				}
			}
			tier, mult, ok := resolve(entry.ev, exchangeKey, u)
			if !ok {
				continue
			}
			out = append(out, maturedNotification{ev: entry.ev, u: u, tier: tier, mult: mult})
		}
	}
	n.mu.Unlock()
	return out
}

func (n *Notifier) handleSignal(msg *nats.Msg, kind string) {
	ev, ok := decodeEvent(msg)
	if !ok {
		return
	}
	exchangeKey := ev.Exchange + ":" + ev.MarketType
	age := ageSeconds(ev, n.now())
	coveredKnown, covered := false, false

	for _, u := range n.cache.snapshot() {
		if age < u.Lifetime || !inMode(ev, u.Mode) {
			continue
		}
		if u.Mode == database.DensityModeV2 {
			if !coveredKnown {
				n.mu.Lock()
				covered, coveredKnown = n.coveredByClusterLocked(ev), true
				n.mu.Unlock()
			}
			if covered {
				continue
			}
		}
		tier, mult, ok := resolve(ev, exchangeKey, u)
		if !ok {
			continue
		}
		n.emit(kind, ev, u, tier, mult)
	}
}

func (n *Notifier) emit(kind string, ev event, u userSettings, tier string, mult float64) {
	notif := Notification{
		UserID:          u.UserID.String(),
		Mode:            u.Mode,
		Kind:            kind,
		Exchange:        ev.Exchange,
		MarketType:      ev.MarketType,
		Symbol:          ev.Symbol,
		BaseAsset:       ev.BaseAsset,
		Side:            ev.Side,
		Price:           ev.Price,
		VolumeUSDT:      ev.VolumeUSDT,
		DistancePercent: ev.DistancePercent,
		Tier:            tier,
		Multiplier:      mult,
		Telegram:        u.Telegram,
	}
	if ev.Kind == "cluster" {
		notif.Cluster = true
		notif.PriceFrom = ev.PriceFrom
		notif.PriceTo = ev.PriceTo
		notif.LevelsCount = len(ev.Levels)
	}
	data, err := json.Marshal(notif)
	if err != nil {
		slog.Error("density notify: marshal failed", "error", err)
		return
	}
	if n.nc == nil {
		return
	}
	if err := n.nc.Publish(subjectNotifyPrefix+kind, data); err != nil {
		slog.Error("density notify: publish failed", "kind", kind, "error", err)
	}
}
