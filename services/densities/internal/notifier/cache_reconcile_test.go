package notifier

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"warden/services/densities/internal/database"
)

func TestLoweringMinSizeResetsSince(t *testing.T) {
	c := NewCache()
	id := uuid.New()
	c.Load(map[uuid.UUID]string{id: database.DensityModeV2}, nil, []database.V2DensitySettings{{UserID: id, MinSize: 200_000}})

	since := func() float64 {
		for _, u := range c.snapshot() {
			if u.UserID == id {
				return u.Since
			}
		}
		t.Fatal("user is not active")
		return 0
	}
	set := func(minSize float64, at time.Time) {
		c.SetUser(UserEntry{UserID: id, Mode: database.DensityModeV2, V2: &database.V2DensitySettings{UserID: id, MinSize: minSize}}, at)
	}

	set(500_000, time.Unix(1_000, 0))
	if got := since(); got != 0 {
		t.Fatalf("raising min size must keep since, got %v", got)
	}
	set(100_000, time.Unix(2_000, 0))
	if got := since(); got != 2_000 {
		t.Fatalf("lowering min size must reset since, got %v", got)
	}
}

func TestReconcileKeepsSinceForUnchangedUsers(t *testing.T) {
	c := NewCache()
	stable := uuid.New()
	switched := uuid.New()
	removed := uuid.New()
	start := time.Unix(1_000, 0)

	c.Load(map[uuid.UUID]string{switched: database.DensityModeLegacy},
		[]database.LegacyDensitySettings{{UserID: stable, TgEnabled: true}, {UserID: switched}, {UserID: removed}},
		[]database.V2DensitySettings{{UserID: switched}})

	later := start.Add(time.Hour)
	added := uuid.New()
	c.Reconcile([]UserEntry{
		{UserID: stable, Legacy: &database.LegacyDensitySettings{UserID: stable, TgEnabled: false}},
		{UserID: switched, Mode: database.DensityModeV2, Legacy: &database.LegacyDensitySettings{UserID: switched}, V2: &database.V2DensitySettings{UserID: switched}},
		{UserID: added, V2: &database.V2DensitySettings{UserID: added}, Mode: database.DensityModeV2},
	}, later)

	laterSec := float64(later.UnixNano()) / 1e9
	byUser := map[uuid.UUID]userSettings{}
	for _, u := range c.snapshot() {
		byUser[u.UserID] = u
	}
	if len(byUser) != 3 {
		t.Fatalf("active users = %d, want 3", len(byUser))
	}
	if u := byUser[stable]; u.Since != 0 || u.Telegram {
		t.Fatalf("stable user must keep since=0 and pick up new flags: %+v", u)
	}
	if u := byUser[switched]; u.Mode != database.DensityModeV2 || u.Since != laterSec {
		t.Fatalf("mode switch must reset since: %+v", u)
	}
	if u := byUser[added]; u.Since != laterSec {
		t.Fatalf("new user must start now: %+v", u)
	}
	if _, ok := byUser[removed]; ok {
		t.Fatal("user missing from settings must be dropped")
	}

	c.SetUser(UserEntry{UserID: stable}, later)
	for _, u := range c.snapshot() {
		if u.UserID == stable {
			t.Fatal("SetUser with empty entry must remove the user")
		}
	}
}
