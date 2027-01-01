package notifier

import (
	"fmt"
	"math/rand"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"

	"warden/services/densities/internal/database"
)

func legacyCovered(alive map[string]*aliveDensity, ev event) bool {
	if ev.Kind == "cluster" {
		return false
	}
	for _, entry := range alive {
		c := entry.ev
		if c.Kind != "cluster" || c.Exchange != ev.Exchange || c.MarketType != ev.MarketType ||
			c.Symbol != ev.Symbol || c.Side != ev.Side {
			continue
		}
		if ev.Price >= c.PriceFrom && ev.Price <= c.PriceTo {
			return true
		}
	}
	return false
}

func legacyCollect(n *Notifier, alive map[string]*aliveDensity) []maturedNotification {
	now := n.now()
	var out []maturedNotification
	for _, entry := range alive {
		age := ageSeconds(entry.ev, now)
		exchangeKey := entry.ev.Exchange + ":" + entry.ev.MarketType
		covered := legacyCovered(alive, entry.ev)
		for _, u := range n.cache.snapshot() {
			if _, done := entry.notified[u.UserID]; done {
				continue
			}
			if age < u.Lifetime || !inMode(entry.ev, u.Mode) {
				continue
			}
			entry.notified[u.UserID] = struct{}{}
			if entry.ev.Crossed1xAt+u.Lifetime < u.Since {
				continue
			}
			if covered && u.Mode == database.DensityModeV2 {
				continue
			}
			tier, mult, ok := resolve(entry.ev, exchangeKey, u)
			if !ok {
				continue
			}
			out = append(out, maturedNotification{ev: entry.ev, u: u, tier: tier, mult: mult})
		}
	}
	return out
}

func signatures(items []maturedNotification) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = fmt.Sprintf("%s|%s|%s", densityKey(item.ev), item.u.UserID, item.tier)
	}
	sort.Strings(out)
	return out
}

func cloneAlive(src map[string]*aliveDensity) map[string]*aliveDensity {
	out := make(map[string]*aliveDensity, len(src))
	for key, entry := range src {
		notified := make(map[uuid.UUID]struct{}, len(entry.notified))
		for id := range entry.notified {
			notified[id] = struct{}{}
		}
		out[key] = &aliveDensity{ev: entry.ev, notified: notified}
	}
	return out
}

func TestCollectMaturedMatchesLegacy(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	now := time.Unix(1_700_000_000, 0)
	var v2 []database.V2DensitySettings
	var legacy []database.LegacyDensitySettings
	for _, lifetime := range []int{0, 5, 30, 60, 300} {
		p := userPrefs(lifetime)
		p.TgEnabled = true
		v2 = append(v2, p)
		l := legacyUser(lifetime)
		l.TgEnabled = true
		legacy = append(legacy, l)
	}
	n := testNotifier(&now, legacy, v2)
	reference := map[string]*aliveDensity{}

	symbols := []string{"AUSDT", "BUSDT", "CUSDT"}
	sides := []string{"bid", "ask"}
	classes := []string{"", "small", "medium", "large"}
	for step := 0; step < 400; step++ {
		now = now.Add(time.Duration(rng.Intn(4)) * time.Second)
		ev := event{
			Exchange:    "binance",
			MarketType:  "futures",
			Symbol:      symbols[rng.Intn(len(symbols))],
			Side:        sides[rng.Intn(len(sides))],
			Price:       float64(100 + rng.Intn(20)),
			VolumeUSDT:  float64(10_000 + rng.Intn(100_000)),
			SizeClass:   classes[rng.Intn(len(classes))],
			BaseSize:    float64(rng.Intn(3)) * 40_000,
			Crossed1xAt: float64(now.Unix() - int64(rng.Intn(400))),
		}
		if rng.Intn(5) == 0 {
			ev.Kind = "cluster"
			ev.ClusterID = fmt.Sprintf("c%d", rng.Intn(6))
			ev.PriceFrom = ev.Price - float64(rng.Intn(5))
			ev.PriceTo = ev.Price + float64(rng.Intn(5))
		}
		switch rng.Intn(4) {
		case 0:
			n.handleAppeared(msgFor(t, ev))
		case 1, 2:
			n.handleUpdated(msgFor(t, ev))
		default:
			n.handleDisappeared(msgFor(t, ev))
		}

		n.mu.Lock()
		reference = cloneAlive(n.alive)
		n.mu.Unlock()

		got := signatures(n.collectMatured())
		want := signatures(legacyCollect(n, reference))
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("step %d: new %v, legacy %v", step, got, want)
		}
		n.mu.Lock()
		for key, entry := range n.alive {
			if len(entry.notified) != len(reference[key].notified) {
				n.mu.Unlock()
				t.Fatalf("step %d: notified set differs for %s", step, key)
			}
		}
		for group, bucket := range n.clusters {
			for key := range bucket {
				if _, ok := n.alive[key]; !ok {
					n.mu.Unlock()
					t.Fatalf("step %d: stale cluster %s in index %s", step, key, group)
				}
			}
		}
		n.mu.Unlock()
	}
}
