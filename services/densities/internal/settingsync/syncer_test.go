package settingsync

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"warden/services/densities/internal/database"
	"warden/services/densities/internal/notifier"
)

var (
	userA = uuid.MustParse("11111111-1111-4111-8111-111111111111")
	userB = uuid.MustParse("22222222-2222-4222-8222-222222222222")
)

func TestParseSection(t *testing.T) {
	raw := `{"mode":"v2","legacy":{"tg_enabled":true,"tier_1_multiplier":2.5,"min_sizes":{"binance_futures":150000},
		"overrides":[{"base_asset":"BTC","visible":true,"min_size":900000}],"min_lifetime_seconds":60},
		"v2":{"tg_enabled":true,"small_visible":true,"hidden_assets":["DOGE"],"min_size":100000,"distance_limit_percent":3,"densities_per_side":4,"colors":{"small":"#fff"}}}`
	got, err := Parse(userA, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode != database.DensityModeV2 || got.Legacy == nil || got.V2 == nil {
		t.Fatalf("parsed %+v", got)
	}
	l := got.Legacy
	if !l.TgEnabled || l.Tier1Multiplier != 2.5 || l.MinSizes["binance_futures"] != 150000 || l.MinLifetimeSeconds != 60 ||
		len(l.Overrides) != 1 || l.Overrides[0].MinSizeSpot != 900000 || l.Overrides[0].MinSizeFutures != 900000 {
		t.Fatalf("legacy %+v", l)
	}
	v := got.V2
	if !v.TgEnabled || !v.SmallVisible || v.HiddenAssets[0] != "DOGE" || v.MinSize != 100000 || v.DistanceLimitPercent != 3 || v.DensitiesPerSide != 4 || v.Colors["small"] != "#fff" {
		t.Fatalf("v2 %+v", v)
	}

	partial, err := Parse(userA, []byte(`{"legacy":{"tg_enabled":true},"v2":{"small_visible":false}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !partial.Legacy.BaseTierVisible || partial.Legacy.Tier1Multiplier != 5 || partial.Legacy.Tier2Multiplier != 10 ||
		partial.Legacy.MinLifetimeSeconds != 300 || partial.Legacy.DistanceLimitPercent != 10 || partial.Legacy.DensitiesPerSide != 5 {
		t.Fatalf("legacy defaults not applied: %+v", partial.Legacy)
	}
	if partial.V2.SmallVisible || !partial.V2.MediumVisible || partial.V2.MinLifetimeSeconds != 300 {
		t.Fatalf("v2 defaults not applied: %+v", partial.V2)
	}

	onlyMode, err := Parse(userB, []byte(`{"mode":"weird"}`))
	if err != nil || onlyMode.Mode != "" || onlyMode.Legacy != nil || onlyMode.V2 != nil {
		t.Fatalf("unknown mode must be ignored: %+v %v", onlyMode, err)
	}
	if _, err := Parse(userB, []byte(`{"v2":{"tg_enabled":"yes"}}`)); err == nil {
		t.Fatal("wrong types must fail")
	}
}

type fakeSettings struct {
	mu       sync.Mutex
	sections map[uuid.UUID]string
}

func (f *fakeSettings) server() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		item := func(id uuid.UUID) map[string]any {
			data := map[string]any{}
			if raw, ok := f.sections[id]; ok {
				data["densities"] = json.RawMessage(raw)
			}
			return map[string]any{"user_id": id.String(), "data": data}
		}
		if r.URL.Path == "/internal/v1/settings/sections" {
			var items []map[string]any
			for id := range f.sections {
				items = append(items, item(id))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "next": ""})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/internal/v1/users/") {
			_ = json.NewEncoder(w).Encode(item(uuid.MustParse(strings.Split(r.URL.Path, "/")[4])))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
}

func activeUsers(c *notifier.Cache, mode string) []uuid.UUID {
	modes := c.ActiveModes()
	var out []uuid.UUID
	for _, id := range []uuid.UUID{userA, userB} {
		if modes[id] == mode {
			out = append(out, id)
		}
	}
	return out
}

func TestSyncerFollowsSettingsEvents(t *testing.T) {
	fake := &fakeSettings{sections: map[uuid.UUID]string{
		userA: `{"mode":"v2","v2":{"tg_enabled":true}}`,
	}}
	srv := fake.server()
	defer srv.Close()
	cache := notifier.NewCache()
	syncer := NewSyncer(NewClient(srv.URL, time.Second, 100), cache, time.Second)
	if n, err := syncer.Load(t.Context()); err != nil || n != 1 {
		t.Fatalf("load: %d %v", n, err)
	}
	if got := activeUsers(cache, database.DensityModeV2); !slices.Equal(got, []uuid.UUID{userA}) {
		t.Fatalf("after load %v", got)
	}

	fake.mu.Lock()
	fake.sections[userB] = `{"legacy":{"tg_enabled":true}}`
	delete(fake.sections, userA)
	fake.mu.Unlock()
	for _, evt := range []map[string]any{
		{"user_id": userA.String(), "kind": "doc", "sections": []string{"app"}},
		{"user_id": userB.String(), "kind": "doc", "sections": []string{"densities"}},
	} {
		data, _ := json.Marshal(evt)
		syncer.HandleEvent(data)
	}
	syncer.HandleEvent([]byte(`{"user_id":"` + userB.String() + `","kind":"drawings"}`))
	if got := activeUsers(cache, database.DensityModeLegacy); !slices.Equal(got, []uuid.UUID{userB}) {
		t.Fatalf("legacy users after events %v", got)
	}
	if got := activeUsers(cache, database.DensityModeV2); !slices.Equal(got, []uuid.UUID{userA}) {
		t.Fatalf("user A event without densities section must be ignored, v2 users %v", got)
	}

	if err := syncer.Resync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := activeUsers(cache, database.DensityModeV2); len(got) != 0 {
		t.Fatalf("resync must drop user A, v2 users %v", got)
	}
}
