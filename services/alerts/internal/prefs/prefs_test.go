package prefs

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
	natstest "github.com/nats-io/nats-server/v2/test"
	"github.com/nats-io/nats.go"

	"warden/services/alerts/internal/settingsclient"
)

var (
	userA = uuid.MustParse("11111111-1111-4111-8111-111111111111")
	userB = uuid.MustParse("22222222-2222-4222-8222-222222222222")
	userC = uuid.MustParse("33333333-3333-4333-8333-333333333333")
)

func mustParse(t *testing.T, id uuid.UUID, raw string) Prefs {
	t.Helper()
	p, err := Parse(id, []byte(raw))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return p
}

func TestRecipientsMatchFormerSQLSemantics(t *testing.T) {
	c := NewCache()
	c.Set(mustParse(t, userA, `{"tg_enabled":true,"aggtrade":{"tg_enabled":true,"binance_futures":true},"aggtrade_min_volume_usd":50000,"aggtrade_min_percent":2,"aggtrade_assets":["BTC"],
		"kline_1m":{"tg_enabled":true,"okx_swap":true},"kline_5m":{"tg_enabled":false,"okx_swap":true},"kline_ignored_assets":["ptb"],"twap_tg_enabled":true,"twap_min_ntl_usd":100000,"uptick_tg_enabled":true}`))
	c.Set(mustParse(t, userB, `{"aggtrade":{"tg_enabled":true,"binance_futures":true,"bybit_linear":true},"aggtrade_assets":[],"kline_5m":{"tg_enabled":true,"okx_swap":true},"twap_tg_enabled":false}`))
	c.Set(mustParse(t, userC, `{"aggtrade":{"tg_enabled":false,"binance_futures":true}}`))
	agg := func(exchange string, netVolume, percent float64, asset string) []uuid.UUID {
		return c.AggtradeRecipients(AggtradeEvent{Exchange: exchange, BaseAsset: asset, NetVolume: netVolume, Percent: percent})
	}

	cases := []struct {
		name string
		got  []uuid.UUID
		want []uuid.UUID
	}{
		{"aggtrade all filters pass", agg("binance_futures", 60000, 2.5, "BTC"), []uuid.UUID{userA, userB}},
		{"aggtrade asset filter", agg("binance_futures", 60000, 2.5, "ETH"), []uuid.UUID{userB}},
		{"aggtrade asset filter case-insensitive", agg("binance_futures", 60000, 2.5, "btc"), []uuid.UUID{userA, userB}},
		{"aggtrade volume below threshold", agg("binance_futures", 40000, 2.5, "BTC"), []uuid.UUID{userB}},
		{"aggtrade percent below threshold", agg("binance_futures", 60000, 1.5, "BTC"), []uuid.UUID{userB}},
		{"aggtrade default percent is 1", agg("bybit_linear", 1, 0.5, "X"), nil},
		{"aggtrade exchange off", agg("okx_swap", 1e9, 10, "BTC"), nil},
		{"kline 1m", c.KlineRecipients("kline_1m", "okx_swap", "BTC"), []uuid.UUID{userA}},
		{"kline ignored asset", c.KlineRecipients("kline_1m", "okx_swap", "PTB"), nil},
		{"kline 5m respects group tg flag", c.KlineRecipients("kline_5m", "okx_swap", "BTC"), []uuid.UUID{userB}},
		{"kline unknown interval", c.KlineRecipients("kline_15m", "okx_swap", "BTC"), nil},
		{"twap threshold", c.TwapRecipients(100000), []uuid.UUID{userA}},
		{"twap below threshold", c.TwapRecipients(99999), nil},
		{"uptick", c.UptickRecipients("okx_swap", "BTC"), []uuid.UUID{userA}},
	}
	for _, tc := range cases {
		if !slices.Equal(tc.got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, tc.got, tc.want)
		}
	}

	if !c.Get(userA).TgEnabled || c.Get(userB).TgEnabled || c.Get(uuid.New()).TrendTgEnabled {
		t.Fatal("Get must return stored flags and zero prefs for unknown users")
	}
}

func TestUptickRecipientsRespectVenues(t *testing.T) {
	c := NewCache()
	c.Set(mustParse(t, userA, `{"uptick_tg_enabled":true,"uptick_venues":["okx_swap"]}`))
	c.Set(mustParse(t, userB, `{"uptick_tg_enabled":true,"uptick_venues":[]}`))
	c.Set(mustParse(t, userC, `{"uptick_tg_enabled":true}`))
	if got := c.UptickRecipients("okx_swap", "BTC"); !slices.Equal(got, []uuid.UUID{userA, userC}) {
		t.Errorf("okx: got %v", got)
	}
	if got := c.UptickRecipients("bybit_linear", "BTC"); !slices.Equal(got, []uuid.UUID{userC}) {
		t.Errorf("bybit: got %v", got)
	}
}

func TestRecipientsApplyIgnoredAssetsAndTradeThresholds(t *testing.T) {
	c := NewCache()
	c.Set(mustParse(t, userA, `{"uptick_tg_enabled":true,"aggtrade":{"tg_enabled":true,"hyperliquid_futures":true}}`))
	c.Set(mustParse(t, userB, `{"uptick_tg_enabled":true,"uptick_ignored_assets":["H100"],"aggtrade":{"tg_enabled":true,"hyperliquid_futures":true},
		"aggtrade_ignored_assets":["KPEPE"],"aggtrade_min_buy_volume_usd":1000,"aggtrade_min_sell_volume_usd":2000,"aggtrade_min_trades":5}`))

	base := AggtradeEvent{Exchange: "hyperliquid_futures", BaseAsset: "BTC", NetVolume: 1, Percent: 1, BuyVolume: 1000, SellVolume: 2000, Trades: 5}
	with := func(edit func(*AggtradeEvent)) []uuid.UUID {
		ev := base
		edit(&ev)
		return c.AggtradeRecipients(ev)
	}
	both := []uuid.UUID{userA, userB}
	onlyA := []uuid.UUID{userA}
	cases := []struct {
		name string
		got  []uuid.UUID
		want []uuid.UUID
	}{
		{"uptick not ignored", c.UptickRecipients("okx_swap", "BTC"), both},
		{"uptick ignored", c.UptickRecipients("okx_swap", "H100"), onlyA},
		{"uptick venues absent means all", c.UptickRecipients("bybit_linear", "BTC"), both},
		{"aggtrade thresholds met", c.AggtradeRecipients(base), both},
		{"aggtrade ignored asset case-insensitive", with(func(ev *AggtradeEvent) { ev.BaseAsset = "kPEPE" }), onlyA},
		{"aggtrade buy volume below threshold", with(func(ev *AggtradeEvent) { ev.BuyVolume = 999 }), onlyA},
		{"aggtrade sell volume below threshold", with(func(ev *AggtradeEvent) { ev.SellVolume = 1999 }), onlyA},
		{"aggtrade trades below threshold", with(func(ev *AggtradeEvent) { ev.Trades = 4 }), onlyA},
	}
	for _, tc := range cases {
		if !slices.Equal(tc.got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, tc.got, tc.want)
		}
	}
}

type fakeSettings struct {
	mu       sync.Mutex
	sections map[uuid.UUID]string
	pages    int
}

func (f *fakeSettings) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		item := func(id uuid.UUID) map[string]any {
			data := map[string]any{}
			if raw, ok := f.sections[id]; ok {
				data["alerts"] = json.RawMessage(raw)
			}
			return map[string]any{"user_id": id.String(), "updated_at": time.Now(), "data": data}
		}
		if r.URL.Path == "/internal/v1/settings/sections" {
			f.pages++
			ids := make([]uuid.UUID, 0, len(f.sections))
			for id := range f.sections {
				ids = append(ids, id)
			}
			slices.SortFunc(ids, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
			after := r.URL.Query().Get("after")
			var page []map[string]any
			for _, id := range ids {
				if after != "" && id.String() <= after {
					continue
				}
				page = append(page, item(id))
				if len(page) == 1 {
					break
				}
			}
			next := ""
			if len(page) == 1 {
				next = page[0]["user_id"].(string)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": page, "next": next})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/internal/v1/users/") {
			id := uuid.MustParse(strings.Split(r.URL.Path, "/")[4])
			_ = json.NewEncoder(w).Encode(item(id))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
}

func TestSyncerLoadsPagesAndFollowsEvents(t *testing.T) {
	fake := &fakeSettings{sections: map[uuid.UUID]string{
		userA: `{"uptick_tg_enabled":true}`,
		userB: `{"uptick_tg_enabled":true}`,
	}}
	srv := httptest.NewServer(fake.handler(t))
	defer srv.Close()

	ns := natstest.RunRandClientPortServer()
	defer ns.Shutdown()
	nc, err := nats.Connect(ns.ClientURL())
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()

	cache := NewCache()
	syncer := NewSyncer(settingsclient.New(srv.URL, time.Second, 1), cache, time.Second)
	if err := syncer.Load(t.Context()); err != nil {
		t.Fatalf("load: %v", err)
	}
	if got := cache.UptickRecipients("okx_swap", "BTC"); !slices.Equal(got, []uuid.UUID{userA, userB}) || fake.pages < 2 {
		t.Fatalf("after load %v pages=%d", got, fake.pages)
	}

	sub, err := syncer.Subscribe(nc)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Unsubscribe()

	fake.mu.Lock()
	fake.sections[userC] = `{"uptick_tg_enabled":true}`
	delete(fake.sections, userA)
	fake.sections[userB] = `{"uptick_tg_enabled":false}`
	fake.mu.Unlock()

	publish := func(user uuid.UUID, kind string, sections ...string) {
		data, _ := json.Marshal(map[string]any{"user_id": user.String(), "kind": kind, "sections": sections})
		if err := nc.Publish(SubjectSettingsUpdated, data); err != nil {
			t.Fatal(err)
		}
	}
	publish(userB, "doc", "app")
	publish(userB, "drawings")
	publish(userA, "doc", "alerts")
	publish(userC, "doc", "alerts", "app")
	_ = nc.Flush()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if slices.Equal(cache.UptickRecipients("okx_swap", "BTC"), []uuid.UUID{userB, userC}) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("events not applied, recipients %v", cache.UptickRecipients("okx_swap", "BTC"))
}

func TestChart(t *testing.T) {
	c := NewCache()
	user := uuid.New()
	c.Set(mustParse(t, user, `{"tg_charts":{"density":{"enabled":true,"interval":"15m"},"price":{"enabled":false,"interval":"1h"}}}`))
	if got := c.Chart(user, ChartDensity); got != (ChartPref{Enabled: true, Interval: "15m"}) {
		t.Fatalf("density = %+v", got)
	}
	if got := c.Chart(user, ChartPrice); got.Enabled {
		t.Fatalf("price = %+v", got)
	}
	if got := c.Chart(user, ChartTrend); got != (ChartPref{}) {
		t.Fatalf("missing section = %+v", got)
	}
	if got := c.Chart(uuid.New(), ChartDensity); got != (ChartPref{}) {
		t.Fatalf("unknown user = %+v", got)
	}
	var missing *Cache
	if got := missing.Chart(user, ChartDensity); got != (ChartPref{}) {
		t.Fatalf("nil cache = %+v", got)
	}
}
