package notifier

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	"warden/services/densities/internal/database"
)

func msgFor(t *testing.T, ev event) *nats.Msg {
	t.Helper()
	data, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	return &nats.Msg{Subject: "density.test", Data: data}
}

func testNotifier(now *time.Time, legacy []database.LegacyDensitySettings, v2 []database.V2DensitySettings) *Notifier {
	modes := map[uuid.UUID]string{}
	for _, s := range v2 {
		modes[s.UserID] = database.DensityModeV2
	}
	cache := NewCache()
	cache.Load(modes, legacy, v2)
	n := NewNotifier(nil, cache)
	n.now = func() time.Time { return *now }
	return n
}

func lifetimeNotifier(now *time.Time, users ...database.V2DensitySettings) *Notifier {
	return testNotifier(now, nil, users)
}

func userPrefs(lifetime int) database.V2DensitySettings {
	return database.V2DensitySettings{
		UserID:             uuid.New(),
		SmallTgEnabled:     true,
		MediumTgEnabled:    true,
		LargeTgEnabled:     true,
		SelectedExchanges:  []string{"binance:futures"},
		MinLifetimeSeconds: lifetime,
	}
}

func legacyUser(lifetime int) database.LegacyDensitySettings {
	return database.LegacyDensitySettings{
		UserID:             uuid.New(),
		BaseTierTgEnabled:  true,
		Tier1TgEnabled:     true,
		Tier2TgEnabled:     true,
		Tier1Multiplier:    5,
		Tier2Multiplier:    10,
		SelectedExchanges:  []string{"binance:futures"},
		MinSizes:           map[string]float64{"binance:futures": 100_000},
		MinLifetimeSeconds: lifetime,
	}
}

func testEvent(firstSeen float64) event {
	return event{
		Exchange: "binance", MarketType: "futures", Symbol: "BTCUSDT", BaseAsset: "BTC",
		Side: "bid", Price: 100, VolumeUSDT: 1_000_000, SizeClass: "medium", Ratio: 250,
		DistancePercent: -1, Crossed1xAt: firstSeen,
	}
}

func TestNotifierWaitsForUserLifetime(t *testing.T) {
	start := time.Unix(1_000, 0)
	now := start
	quick := userPrefs(0)
	patient := userPrefs(300)
	n := lifetimeNotifier(&now, quick, patient)

	n.handleAppeared(msgFor(t, testEvent(float64(start.Unix()))))

	got := n.collectMatured()
	if len(got) != 1 || got[0].u.UserID != quick.UserID || got[0].tier != "tier_1" {
		t.Fatalf("expected only the zero-lifetime user right away, got %+v", got)
	}
	if again := n.collectMatured(); len(again) != 0 {
		t.Fatalf("each user is notified once, got %d", len(again))
	}

	now = start.Add(299 * time.Second)
	if got := n.collectMatured(); len(got) != 0 {
		t.Fatalf("too early for patient user, got %d", len(got))
	}

	now = start.Add(301 * time.Second)
	got = n.collectMatured()
	if len(got) != 1 || got[0].u.UserID != patient.UserID {
		t.Fatalf("expected patient user after lifetime, got %+v", got)
	}
}

func TestNotifierSkipsDensityGoneBeforeLifetime(t *testing.T) {
	start := time.Unix(1_000, 0)
	now := start
	n := lifetimeNotifier(&now, userPrefs(60))
	ev := testEvent(float64(start.Unix()))

	n.handleAppeared(msgFor(t, ev))
	now = start.Add(30 * time.Second)
	n.handleDisappeared(msgFor(t, ev))
	now = start.Add(90 * time.Second)
	if got := n.collectMatured(); len(got) != 0 {
		t.Fatalf("density that vanished must not notify, got %d", len(got))
	}
}

func TestNotifierUpdatedAfterRestartDoesNotReplayOldDensities(t *testing.T) {
	start := time.Unix(10_000, 0)
	now := start
	young := userPrefs(3600)
	old := userPrefs(60)
	n := lifetimeNotifier(&now, young, old)

	n.handleUpdated(msgFor(t, testEvent(float64(start.Unix()-600))))
	if got := n.collectMatured(); len(got) != 0 {
		t.Fatalf("densities already older than lifetime must not be replayed, got %d", len(got))
	}

	now = start.Add(3001 * time.Second)
	got := n.collectMatured()
	if len(got) != 1 || got[0].u.UserID != young.UserID {
		t.Fatalf("user with longer lifetime is notified once it matures, got %+v", got)
	}
}

func TestNotifierSuppressesDensitiesInsideCluster(t *testing.T) {
	start := time.Unix(1_000, 0)
	now := start
	n := lifetimeNotifier(&now, userPrefs(0))

	cluster := testEvent(float64(start.Unix()))
	cluster.Kind = "cluster"
	cluster.ClusterID = "c1"
	cluster.Side = "ask"
	cluster.Price = 0.791
	cluster.PriceFrom = 0.791
	cluster.PriceTo = 0.794
	n.handleAppeared(msgFor(t, cluster))

	inside := testEvent(float64(start.Unix()))
	inside.Side = "ask"
	inside.Price = 0.792
	n.handleAppeared(msgFor(t, inside))

	outside := testEvent(float64(start.Unix()))
	outside.Side = "ask"
	outside.Price = 0.9
	n.handleAppeared(msgFor(t, outside))

	got := n.collectMatured()
	prices := map[float64]bool{}
	for _, m := range got {
		prices[m.ev.Price] = true
	}
	if len(got) != 2 || !prices[0.791] || !prices[0.9] || prices[0.792] {
		t.Fatalf("expected cluster and outside density only, got %+v", prices)
	}
}

func legacyEvent(firstSeen float64, volume float64) event {
	return event{
		Exchange: "binance", MarketType: "futures", Symbol: "BTCUSDT", BaseAsset: "BTC",
		Side: "bid", Price: 100, VolumeUSDT: volume, BaseSize: 100_000,
		DistancePercent: -1, Crossed1xAt: firstSeen,
	}
}

func TestLegacyUserGetsLegacyTier(t *testing.T) {
	start := time.Unix(1_000, 0)
	now := start
	legacy := legacyUser(0)
	v2 := userPrefs(0)
	n := testNotifier(&now, []database.LegacyDensitySettings{legacy}, []database.V2DensitySettings{v2})

	n.handleAppeared(msgFor(t, legacyEvent(float64(start.Unix()), 600_000)))

	got := n.collectMatured()
	if len(got) != 1 || got[0].u.UserID != legacy.UserID || got[0].u.Mode != database.DensityModeLegacy {
		t.Fatalf("expected only the legacy user, got %+v", got)
	}
	if got[0].tier != "tier_1" || got[0].mult != 6 {
		t.Fatalf("expected tier_1 at 6x, got %s %v", got[0].tier, got[0].mult)
	}
}

func TestLegacyWaitsUntilWallReachesBase(t *testing.T) {
	start := time.Unix(1_000, 0)
	now := start
	legacy := legacyUser(60)
	n := testNotifier(&now, []database.LegacyDensitySettings{legacy}, nil)

	small := legacyEvent(float64(start.Unix()), 50_000)
	small.SizeClass = "small"
	n.handleAppeared(msgFor(t, small))
	now = start.Add(120 * time.Second)
	if got := n.collectMatured(); len(got) != 0 {
		t.Fatalf("wall below legacy base must not notify, got %+v", got)
	}

	grown := small
	grown.VolumeUSDT = 150_000
	n.handleUpdated(msgFor(t, grown))
	got := n.collectMatured()
	if len(got) != 1 || got[0].tier != "base_tier" {
		t.Fatalf("expected base tier once wall reaches base, got %+v", got)
	}
}

func TestV2WaitsUntilWallReachesMinSize(t *testing.T) {
	start := time.Unix(1_000, 0)
	now := start
	user := userPrefs(60)
	user.MinSize = 100_000
	n := lifetimeNotifier(&now, user)

	small := testEvent(float64(start.Unix()))
	small.SizeClass = "large"
	small.VolumeUSDT = 40_000
	n.handleAppeared(msgFor(t, small))
	now = start.Add(120 * time.Second)
	if got := n.collectMatured(); len(got) != 0 {
		t.Fatalf("large wall below min size must not notify, got %+v", got)
	}

	grown := small
	grown.VolumeUSDT = 150_000
	n.handleUpdated(msgFor(t, grown))
	got := n.collectMatured()
	if len(got) != 1 || got[0].tier != "tier_2" {
		t.Fatalf("expected one notification once wall reaches min size, got %+v", got)
	}
	if got := n.collectMatured(); len(got) != 0 {
		t.Fatalf("wall must notify only once, got %+v", got)
	}
}

func TestLegacyIgnoresClusters(t *testing.T) {
	start := time.Unix(1_000, 0)
	now := start
	legacy := legacyUser(0)
	v2 := userPrefs(0)
	n := testNotifier(&now, []database.LegacyDensitySettings{legacy}, []database.V2DensitySettings{v2})

	cluster := testEvent(float64(start.Unix()))
	cluster.Kind = "cluster"
	cluster.ClusterID = "c1"
	cluster.PriceFrom = 99
	cluster.PriceTo = 101
	n.handleAppeared(msgFor(t, cluster))

	inside := legacyEvent(float64(start.Unix()), 600_000)
	inside.SizeClass = "medium"
	n.handleAppeared(msgFor(t, inside))

	byUser := map[uuid.UUID][]bool{}
	for _, m := range n.collectMatured() {
		byUser[m.u.UserID] = append(byUser[m.u.UserID], m.ev.Kind == "cluster")
	}
	if fmt.Sprint(byUser[legacy.UserID]) != "[false]" {
		t.Fatalf("legacy user gets the density and no cluster, got %v", byUser[legacy.UserID])
	}
	if fmt.Sprint(byUser[v2.UserID]) != "[true]" {
		t.Fatalf("v2 user gets only the cluster, got %v", byUser[v2.UserID])
	}
}

func TestModeSwitchUsesActiveSettings(t *testing.T) {
	start := time.Unix(1_000, 0)
	now := start
	legacy := legacyUser(0)
	v2 := userPrefs(0)
	v2.UserID = legacy.UserID
	cache := NewCache()
	cache.Load(nil, []database.LegacyDensitySettings{legacy}, []database.V2DensitySettings{v2})
	n := NewNotifier(nil, cache)
	n.now = func() time.Time { return now }

	onlyV2 := testEvent(float64(start.Unix()))
	n.handleAppeared(msgFor(t, onlyV2))
	if got := n.collectMatured(); len(got) != 0 {
		t.Fatalf("user without a mode row is legacy and must skip v2-only walls, got %+v", got)
	}

	now = start.Add(10 * time.Second)
	cache.SetMode(legacy.UserID, database.DensityModeV2, now)
	if got := n.collectMatured(); len(got) != 0 {
		t.Fatalf("walls matured before the switch must not flood, got %+v", got)
	}
	onlyV2.Price = 101
	onlyV2.Crossed1xAt = float64(now.Unix())
	n.handleAppeared(msgFor(t, onlyV2))
	got := n.collectMatured()
	if len(got) != 1 || got[0].u.Mode != database.DensityModeV2 || got[0].tier != "tier_1" {
		t.Fatalf("after switching to v2 the wall notifies by v2 class, got %+v", got)
	}
}
