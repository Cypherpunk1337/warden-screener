package sections

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
)

const (
	Alerts    = "alerts"
	Densities = "densities"
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

var impulseGroups = []string{"aggtrade", "kline_1m", "kline_5m"}

var alertBools = []string{"tg_enabled", "trend_tg_enabled", "twap_enabled", "twap_tg_enabled", "uptick_tg_enabled"}

var alertNonNegativeInts = []string{"aggtrade_min_volume_usd", "aggtrade_min_buy_volume_usd", "aggtrade_min_sell_volume_usd", "aggtrade_min_trades"}

var (
	tgChartIntervals = []string{"1m", "5m", "15m", "1h", "4h"}
	tgChartSections  = []string{"price", "trend", "aggtrade", "kline_1m", "kline_5m", "uptick", "density"}
)

var alertAssetLists = []string{"aggtrade_assets", "aggtrade_ignored_assets", "kline_ignored_assets", "uptick_ignored_assets"}

var densityLegacyBools = []string{
	"tg_enabled", "base_tier_tg_enabled", "tier_1_tg_enabled", "tier_2_tg_enabled",
	"approach_tg_enabled", "erosion_tg_enabled", "base_tier_visible", "tier_1_visible", "tier_2_visible",
}

var densityV2Bools = []string{
	"tg_enabled", "small_tg_enabled", "medium_tg_enabled", "large_tg_enabled",
	"approach_tg_enabled", "erosion_tg_enabled", "small_visible", "medium_visible", "large_visible",
}

func sectionChanged(prev, next map[string]any, name string) (any, bool) {
	v, ok := next[name]
	if !ok {
		return nil, false
	}
	return v, !reflect.DeepEqual(prev[name], v)
}

func Validate(prev, next map[string]any) error {
	if v, changed := sectionChanged(prev, next, Alerts); changed {
		if err := normalizeAlerts(v); err != nil {
			return err
		}
	}
	if v, changed := sectionChanged(prev, next, Densities); changed {
		if err := normalizeDensities(v); err != nil {
			return err
		}
	}
	return nil
}

func boolAt(doc map[string]any, path []string) bool {
	parent, ok := objectAt(doc, path[:len(path)-1])
	if !ok {
		return false
	}
	b, _ := parent[path[len(path)-1]].(bool)
	return b
}

func objectAt(doc map[string]any, path []string) (map[string]any, bool) {
	cur := doc
	for _, key := range path {
		next, ok := cur[key].(map[string]any)
		if !ok {
			return nil, false
		}
		cur = next
	}
	return cur, cur != nil
}

func normalizeAlerts(v any) error {
	obj, ok := v.(map[string]any)
	if !ok {
		return invalid(Alerts, "must be an object")
	}
	for _, key := range alertBools {
		if err := expectBool(obj, Alerts, key); err != nil {
			return err
		}
	}
	for _, group := range impulseGroups {
		raw, present := obj[group]
		if !present {
			continue
		}
		g, ok := raw.(map[string]any)
		if !ok {
			return invalid(Alerts+"."+group, "must be an object")
		}
		for key := range g {
			if err := expectBool(g, Alerts+"."+group, key); err != nil {
				return err
			}
		}
	}
	if err := normalizeInt(obj, Alerts, "twap_min_ntl_usd"); err != nil {
		return err
	}
	for _, key := range alertNonNegativeInts {
		if err := normalizeInt(obj, Alerts, key); err != nil {
			return err
		}
		if n, ok := number(obj[key]); ok && n < 0 {
			obj[key] = json.Number("0")
		}
	}
	if raw, present := obj["aggtrade_min_percent"]; present {
		f, ok := number(raw)
		if !ok {
			return invalid(Alerts+".aggtrade_min_percent", "must be a number")
		}
		if f < 1 {
			obj["aggtrade_min_percent"] = json.Number("1")
		}
	}
	for _, key := range alertAssetLists {
		raw, present := obj[key]
		if !present {
			continue
		}
		assets, err := sanitizeAssets(raw, Alerts+"."+key)
		if err != nil {
			return err
		}
		obj[key] = assets
	}
	if raw, present := obj["tg_charts"]; present {
		if err := validateTgCharts(raw); err != nil {
			return err
		}
	}
	if raw, present := obj["uptick_venues"]; present {
		venues, err := sanitizeKeys(raw, Alerts+".uptick_venues")
		if err != nil {
			return err
		}
		obj["uptick_venues"] = venues
	}
	return nil
}

func validateTgCharts(v any) error {
	path := Alerts + ".tg_charts"
	charts, ok := v.(map[string]any)
	if !ok {
		return invalid(path, "must be an object")
	}
	for section, raw := range charts {
		if !slices.Contains(tgChartSections, section) {
			return invalid(path+"."+section, "unknown section")
		}
		chart, ok := raw.(map[string]any)
		if !ok {
			return invalid(path+"."+section, "must be an object")
		}
		if err := expectBool(chart, path+"."+section, "enabled"); err != nil {
			return err
		}
		if interval, present := chart["interval"]; present {
			value, ok := interval.(string)
			if !ok || !slices.Contains(tgChartIntervals, value) {
				return invalid(path+"."+section+".interval", "must be one of the supported intervals")
			}
		}
	}
	return nil
}

func normalizeDensities(v any) error {
	obj, ok := v.(map[string]any)
	if !ok {
		return invalid(Densities, "must be an object")
	}
	if raw, present := obj["mode"]; present {
		if raw != "legacy" && raw != "v2" {
			return invalid(Densities+".mode", "must be legacy or v2")
		}
	}
	if raw, present := obj["legacy"]; present {
		if err := normalizeDensityMode(raw, Densities+".legacy", densityLegacyBools, true); err != nil {
			return err
		}
	}
	if raw, present := obj["v2"]; present {
		if err := normalizeDensityMode(raw, Densities+".v2", densityV2Bools, false); err != nil {
			return err
		}
	}
	return nil
}

func normalizeDensityMode(v any, path string, bools []string, legacy bool) error {
	obj, ok := v.(map[string]any)
	if !ok {
		return invalid(path, "must be an object")
	}
	for _, key := range bools {
		if err := expectBool(obj, path, key); err != nil {
			return err
		}
	}
	for _, key := range []string{"min_lifetime_seconds", "densities_per_side"} {
		if err := normalizeInt(obj, path, key); err != nil {
			return err
		}
		if n, ok := number(obj[key]); ok && n < 0 {
			return invalid(path+"."+key, "must not be negative")
		}
	}
	if raw, present := obj["distance_limit_percent"]; present {
		f, ok := number(raw)
		if !ok || f <= 0 {
			return invalid(path+".distance_limit_percent", "must be a positive number")
		}
	}
	if err := expectStringArray(obj, path, "selected_exchanges"); err != nil {
		return err
	}
	if err := expectStringMap(obj, path, "colors"); err != nil {
		return err
	}
	if legacy {
		for _, key := range []string{"tier_1_multiplier", "tier_2_multiplier"} {
			if raw, present := obj[key]; present {
				f, ok := number(raw)
				if !ok || f <= 0 {
					return invalid(path+"."+key, "must be a positive number")
				}
			}
		}
		if raw, present := obj["min_sizes"]; present {
			m, ok := raw.(map[string]any)
			if !ok {
				return invalid(path+".min_sizes", "must be an object")
			}
			for k, item := range m {
				if _, ok := number(item); !ok {
					return invalid(path+".min_sizes."+k, "must be a number")
				}
			}
		}
		if raw, present := obj["overrides"]; present {
			if err := validateOverrides(raw, path+".overrides"); err != nil {
				return err
			}
		}
		return nil
	}
	if raw, present := obj["min_size"]; present {
		f, ok := number(raw)
		if !ok || f < 0 {
			return invalid(path+".min_size", "must be a non-negative number")
		}
	}
	return expectStringArray(obj, path, "hidden_assets")
}

func validateOverrides(v any, path string) error {
	list, ok := v.([]any)
	if !ok {
		return invalid(path, "must be an array")
	}
	for i, item := range list {
		o, ok := item.(map[string]any)
		if !ok {
			return invalid(fmt.Sprintf("%s[%d]", path, i), "must be an object")
		}
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		if s, ok := o["base_asset"].(string); !ok || strings.TrimSpace(s) == "" {
			return invalid(itemPath+".base_asset", "must be a non-empty string")
		}
		if err := expectBool(o, itemPath, "visible"); err != nil {
			return err
		}
		for _, key := range []string{"min_size_spot", "min_size_futures", "tier_1_multiplier", "tier_2_multiplier"} {
			if raw, present := o[key]; present && raw != nil {
				if _, ok := number(raw); !ok {
					return invalid(itemPath+"."+key, "must be a number")
				}
			}
		}
		if err := expectStringArray(o, itemPath, "exchanges"); err != nil {
			return err
		}
	}
	return nil
}

func expectBool(obj map[string]any, path, key string) error {
	raw, present := obj[key]
	if !present {
		return nil
	}
	if _, ok := raw.(bool); !ok {
		return invalid(path+"."+key, "must be a boolean")
	}
	return nil
}

func expectStringArray(obj map[string]any, path, key string) error {
	raw, present := obj[key]
	if !present {
		return nil
	}
	list, ok := raw.([]any)
	if !ok {
		return invalid(path+"."+key, "must be an array of strings")
	}
	for _, item := range list {
		if _, ok := item.(string); !ok {
			return invalid(path+"."+key, "must be an array of strings")
		}
	}
	return nil
}

func expectStringMap(obj map[string]any, path, key string) error {
	raw, present := obj[key]
	if !present {
		return nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return invalid(path+"."+key, "must be an object of strings")
	}
	for _, item := range m {
		if _, ok := item.(string); !ok {
			return invalid(path+"."+key, "must be an object of strings")
		}
	}
	return nil
}

func normalizeInt(obj map[string]any, path, key string) error {
	raw, present := obj[key]
	if !present {
		return nil
	}
	f, ok := number(raw)
	if !ok {
		return invalid(path+"."+key, "must be a number")
	}
	obj[key] = json.Number(fmt.Sprintf("%d", int64(math.Floor(f))))
	return nil
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	default:
		return 0, false
	}
}

func sanitizeAssets(v any, path string) ([]any, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, invalid(path, "must be an array of strings")
	}
	out := make([]any, 0, len(list))
	seen := make(map[string]struct{}, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, invalid(path, "must be an array of strings")
		}
		normalized := strings.ToUpper(strings.Join(strings.Fields(s), ""))
		if normalized == "" {
			continue
		}
		if _, dup := seen[normalized]; dup {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	return out, nil
}

func sanitizeKeys(v any, path string) ([]any, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, invalid(path, "must be an array of strings")
	}
	out := make([]any, 0, len(list))
	seen := make(map[string]struct{}, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, invalid(path, "must be an array of strings")
		}
		key := strings.TrimSpace(s)
		if key == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	return out, nil
}

func invalid(path, message string) error {
	return &ValidationError{Message: path + " " + message}
}
