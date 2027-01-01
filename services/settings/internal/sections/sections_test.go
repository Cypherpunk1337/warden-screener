package sections

import (
	"encoding/json"
	"errors"
	"testing"

	"warden/services/settings/internal/mergepatch"
)

func doc(t *testing.T, s string) map[string]any {
	t.Helper()
	m, err := mergepatch.DecodeObject([]byte(s))
	if err != nil {
		t.Fatalf("decode %s: %v", s, err)
	}
	return m
}

func TestValidateNormalizesAlerts(t *testing.T) {
	next := doc(t, `{"alerts":{"aggtrade_min_volume_usd":-5,"aggtrade_min_percent":0.5,"twap_min_ntl_usd":1500.7,"aggtrade_assets":[" btc ","eth","BTC",""],
		"aggtrade_ignored_assets":["kpepe","KPEPE"],"kline_ignored_assets":[" ptb","PTB"],"uptick_ignored_assets":[" h100 "],"aggtrade_min_buy_volume_usd":-1,"aggtrade_min_sell_volume_usd":2500.9,"aggtrade_min_trades":3.7,"uptick_venues":[" okx_swap ","okx_swap",""]}}`)
	if err := Validate(map[string]any{}, next); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	got, _ := json.Marshal(next)
	want := `{"alerts":{"aggtrade_assets":["BTC","ETH"],"aggtrade_ignored_assets":["KPEPE"],"aggtrade_min_buy_volume_usd":0,"aggtrade_min_percent":1,` +
		`"aggtrade_min_sell_volume_usd":2500,"aggtrade_min_trades":3,"aggtrade_min_volume_usd":0,"kline_ignored_assets":["PTB"],"twap_min_ntl_usd":1500,"uptick_ignored_assets":["H100"],"uptick_venues":["okx_swap"]}}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestValidateAcceptsTgCharts(t *testing.T) {
	for _, section := range []string{"price", "trend", "aggtrade", "kline_1m", "kline_5m", "uptick", "density"} {
		for _, interval := range []string{"1m", "5m", "15m", "1h", "4h"} {
			body := `{"alerts":{"tg_charts":{"` + section + `":{"enabled":true,"interval":"` + interval + `"}}}}`
			if err := Validate(map[string]any{}, doc(t, body)); err != nil {
				t.Fatalf("%s %s: %v", section, interval, err)
			}
		}
	}
}

func TestValidateRejectsWrongTypes(t *testing.T) {
	cases := []string{
		`{"alerts":[]}`,
		`{"alerts":{"tg_enabled":"yes"}}`,
		`{"alerts":{"tg_charts":[]}}`,
		`{"alerts":{"tg_charts":{"price":true}}}`,
		`{"alerts":{"tg_charts":{"unknown":{"enabled":true}}}}`,
		`{"alerts":{"tg_charts":{"price":{"enabled":"yes"}}}}`,
		`{"alerts":{"tg_charts":{"price":{"enabled":true,"interval":"2d"}}}}`,
		`{"alerts":{"tg_charts":{"price":{"enabled":true,"interval":5}}}}`,
		`{"alerts":{"aggtrade":{"binance_futures":1}}}`,
		`{"alerts":{"aggtrade_assets":[1]}}`,
		`{"alerts":{"uptick_ignored_assets":"H100"}}`,
		`{"alerts":{"aggtrade_ignored_assets":[null]}}`,
		`{"alerts":{"aggtrade_min_trades":"5"}}`,
		`{"alerts":{"uptick_venues":{"okx_swap":true}}}`,
		`{"alerts":{"aggtrade_min_percent":"x"}}`,
		`{"densities":{"mode":"v3"}}`,
		`{"densities":{"v2":{"distance_limit_percent":0}}}`,
		`{"densities":{"v2":{"min_lifetime_seconds":-1}}}`,
		`{"densities":{"v2":{"min_size":-1}}}`,
		`{"densities":{"v2":{"min_size":"big"}}}`,
		`{"densities":{"legacy":{"tier_1_multiplier":0}}}`,
		`{"densities":{"legacy":{"min_sizes":{"binance":"big"}}}}`,
		`{"densities":{"legacy":{"overrides":[{"base_asset":""}]}}}`,
		`{"densities":{"v2":{"colors":{"small":1}}}}`,
	}
	for _, c := range cases {
		err := Validate(map[string]any{}, doc(t, c))
		var verr *ValidationError
		if !errors.As(err, &verr) {
			t.Errorf("Validate(%s) = %v, want ValidationError", c, err)
		}
	}
}

func TestValidateSkipsUnchangedTypedSections(t *testing.T) {
	broken := `{"alerts":{"tg_enabled":"legacy-garbage"},"densities":{"v2":{"distance_limit_percent":0}}}`
	prev := doc(t, broken)
	next := doc(t, broken)
	next["app"] = map[string]any{"x": true}
	if err := Validate(prev, next); err != nil {
		t.Fatalf("unrelated edit must pass despite stale invalid typed sections: %v", err)
	}
	next["densities"].(map[string]any)["mode"] = "v2"
	var verr *ValidationError
	if err := Validate(prev, next); !errors.As(err, &verr) {
		t.Fatalf("changed typed section must be validated, got %v", err)
	}
}
