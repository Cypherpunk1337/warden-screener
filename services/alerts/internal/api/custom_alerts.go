package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"warden/internal/localuser"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	"warden/services/alerts/internal/custom"
	"warden/services/alerts/internal/database"
)

type customConditionDTO struct {
	Metric    string  `json:"metric"`
	Window    string  `json:"window"`
	Op        string  `json:"op"`
	Value     float64 `json:"value"`
	Direction string  `json:"direction"`
}

type customAlertDTO struct {
	ID              uuid.UUID            `json:"id"`
	Name            string               `json:"name"`
	Markets         []string             `json:"markets"`
	BaseAssets      []string             `json:"base_assets"`
	ExcludedAssets  []string             `json:"excluded_base_assets"`
	Logic           string               `json:"logic"`
	Conditions      []customConditionDTO `json:"conditions"`
	MinVolume24hUSD float64              `json:"min_volume24h_usd"`
	CooldownSec     int                  `json:"cooldown_sec"`
	TelegramEnabled bool                 `json:"telegram_enabled"`
	TgChartEnabled  bool                 `json:"tg_chart_enabled"`
	TgChartInterval string               `json:"tg_chart_interval"`
	SoundID         string               `json:"sound_id"`
	RepeatActive    bool                 `json:"repeat_while_active"`
	OpenTigerTrade  bool                 `json:"open_tigertrade"`
	OpenVataga      bool                 `json:"open_vataga"`
	LinkGroup       string               `json:"tigertrade_link_group"`
	Enabled         bool                 `json:"enabled"`
	CreatedAt       time.Time            `json:"created_at"`
}

const defaultTgChartInterval = "1m"

type customAlertRequest struct {
	Name            string               `json:"name"`
	Markets         []string             `json:"markets"`
	BaseAssets      []string             `json:"base_assets"`
	ExcludedAssets  []string             `json:"excluded_base_assets"`
	Logic           string               `json:"logic"`
	Conditions      []customConditionDTO `json:"conditions"`
	MinVolume24hUSD float64              `json:"min_volume24h_usd"`
	CooldownSec     int                  `json:"cooldown_sec"`
	TelegramEnabled bool                 `json:"telegram_enabled"`
	TgChartEnabled  bool                 `json:"tg_chart_enabled"`
	TgChartInterval string               `json:"tg_chart_interval"`
	SoundID         string               `json:"sound_id"`
	RepeatActive    bool                 `json:"repeat_while_active"`
	OpenTigerTrade  bool                 `json:"open_tigertrade"`
	OpenVataga      bool                 `json:"open_vataga"`
	LinkGroup       string               `json:"tigertrade_link_group"`
	Enabled         *bool                `json:"enabled"`
}

type customAlertListResponse struct {
	Items []customAlertDTO `json:"items"`
	Count int              `json:"count"`
}

type catalogResponse struct {
	Metrics         []custom.MetricSpec    `json:"metrics"`
	Windows         []custom.WindowSpec    `json:"windows"`
	Markets         []custom.MarketSpec    `json:"markets"`
	Ops             map[string]string      `json:"ops"`
	OpDescriptions  map[string]string      `json:"op_descriptions"`
	Directions      []custom.DirectionSpec `json:"directions"`
	SymbolLevel     []string               `json:"symbol_level_metrics"`
	DirectionMetric []string               `json:"direction_metrics"`
	Presets         []custom.Preset        `json:"presets"`
	ConditionsLimit int                    `json:"conditions_limit"`
	CooldownMinSec  int                    `json:"cooldown_min_sec"`
	MaxPerHour      int                    `json:"max_per_hour"`
	Incomplete      map[string][]string    `json:"incomplete_windows"`
	BaseAssetsMax   int                    `json:"base_assets_max"`
	NameMaxLen      int                    `json:"name_max_len"`
}

func toCustomAlertDTO(a database.CustomAlert) customAlertDTO {
	conditions := make([]customConditionDTO, len(a.Conditions))
	for i, c := range a.Conditions {
		conditions[i] = customConditionDTO{Metric: c.Metric, Window: c.Window, Op: c.Op, Value: c.Value, Direction: c.Direction}
	}
	markets := a.Markets
	if markets == nil {
		markets = []string{}
	}
	baseAssets := a.BaseAssets
	if baseAssets == nil {
		baseAssets = []string{}
	}
	excludedAssets := a.ExcludedAssets
	if excludedAssets == nil {
		excludedAssets = []string{}
	}
	return customAlertDTO{
		ID:              a.ID,
		Name:            a.Name,
		Markets:         markets,
		BaseAssets:      baseAssets,
		ExcludedAssets:  excludedAssets,
		Logic:           a.Logic,
		Conditions:      conditions,
		MinVolume24hUSD: a.MinVolume24hUSD,
		CooldownSec:     a.CooldownSec,
		TelegramEnabled: a.TelegramEnabled,
		TgChartEnabled:  a.TgChartEnabled,
		TgChartInterval: a.TgChartInterval,
		SoundID:         a.SoundID,
		RepeatActive:    a.RepeatActive,
		OpenTigerTrade:  a.OpenTigerTrade,
		OpenVataga:      a.OpenVataga,
		LinkGroup:       a.LinkGroup,
		Enabled:         a.Enabled,
		CreatedAt:       a.CreatedAt,
	}
}

func (h *Handler) validateCustomAlert(req customAlertRequest) (database.CustomAlert, string) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > h.customAlertNameMaxLen {
		return database.CustomAlert{}, "invalid name"
	}

	if len(req.Markets) == 0 {
		return database.CustomAlert{}, "at least one market is required"
	}
	markets := make([]string, 0, len(req.Markets))
	for _, m := range req.Markets {
		market := strings.ToLower(strings.TrimSpace(m))
		exchange, marketType, ok := custom.SplitMarket(market)
		if !ok || !isSupportedMarket(exchange, marketType) {
			return database.CustomAlert{}, "unsupported market " + m
		}
		markets = append(markets, market)
	}

	baseAssets := normalizeAssets(req.BaseAssets)
	if len(baseAssets) > h.customAlertSymbolsMax {
		return database.CustomAlert{}, "too many base assets"
	}

	excludedAssets := normalizeAssets(req.ExcludedAssets)
	if len(excludedAssets) > h.customAlertSymbolsMax {
		return database.CustomAlert{}, "too many excluded base assets"
	}
	for _, asset := range excludedAssets {
		for _, included := range baseAssets {
			if asset == included {
				return database.CustomAlert{}, "asset " + asset + " is both selected and excluded"
			}
		}
	}

	logic := strings.ToLower(strings.TrimSpace(req.Logic))
	if logic == "" {
		logic = custom.LogicAll
	}
	if logic != custom.LogicAll && logic != custom.LogicAny {
		return database.CustomAlert{}, "invalid logic"
	}

	if len(req.Conditions) == 0 {
		return database.CustomAlert{}, "at least one condition is required"
	}
	if len(req.Conditions) > h.customLimits.ConditionsMax() {
		return database.CustomAlert{}, "слишком много условий в одном правиле"
	}

	conditions := make([]database.CustomCondition, 0, len(req.Conditions))
	for _, c := range req.Conditions {
		metric := strings.TrimSpace(c.Metric)
		window := strings.TrimSpace(c.Window)
		op := strings.TrimSpace(c.Op)

		if !custom.ValidMetric(metric) {
			return database.CustomAlert{}, "unknown metric " + metric
		}
		if !h.customLimits.ValidWindow(window) {
			return database.CustomAlert{}, "unknown window " + window
		}
		if op == custom.OpRatioGreater && !h.customLimits.WindowSupportsRatio(window) {
			return database.CustomAlert{}, "сравнение с обычным недоступно для окна " + window
		}
		if !custom.ValidOp(metric, op) {
			return database.CustomAlert{}, "operator " + op + " is not allowed for " + metric
		}
		spec, _ := custom.MetricByName(metric)
		if spec.MinValue != nil && c.Value < *spec.MinValue {
			return database.CustomAlert{}, "value below allowed minimum for " + metric
		}
		if spec.MaxValue != nil && c.Value > *spec.MaxValue {
			return database.CustomAlert{}, "value above allowed maximum for " + metric
		}
		if spec.MinValue == nil && c.Value <= 0 {
			return database.CustomAlert{}, "value must be positive"
		}
		direction := strings.TrimSpace(c.Direction)
		if direction == custom.DirectionAny {
			direction = ""
		}
		if !custom.ValidDirection(direction) {
			return database.CustomAlert{}, "unknown direction " + direction
		}
		if direction != "" && !custom.DirectionApplies(metric) {
			return database.CustomAlert{}, "direction is not applicable to " + metric
		}

		conditions = append(conditions, database.CustomCondition{
			Metric:    metric,
			Window:    window,
			Op:        op,
			Value:     c.Value,
			Direction: direction,
		})
	}

	if req.CooldownSec < h.customAlertCooldownMin {
		return database.CustomAlert{}, "cooldown is below the allowed minimum"
	}
	if req.MinVolume24hUSD < 0 {
		return database.CustomAlert{}, "invalid min_volume24h_usd"
	}

	telegramEnabled := req.TelegramEnabled

	tgChartInterval := req.TgChartInterval
	if tgChartInterval == "" {
		tgChartInterval = defaultTgChartInterval
	}
	if !validTgChartInterval(tgChartInterval) {
		return database.CustomAlert{}, "invalid telegram chart interval"
	}

	soundID := strings.TrimSpace(req.SoundID)
	if !validSoundID(soundID) {
		return database.CustomAlert{}, "invalid sound id"
	}

	linkGroup := strings.TrimSpace(req.LinkGroup)
	if !validLinkGroup(linkGroup) {
		return database.CustomAlert{}, "invalid tigertrade link group"
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	return database.CustomAlert{
		Name:            name,
		Markets:         markets,
		BaseAssets:      baseAssets,
		ExcludedAssets:  excludedAssets,
		Logic:           logic,
		Conditions:      conditions,
		MinVolume24hUSD: req.MinVolume24hUSD,
		CooldownSec:     req.CooldownSec,
		TelegramEnabled: telegramEnabled,
		TgChartEnabled:  req.TgChartEnabled,
		TgChartInterval: tgChartInterval,
		SoundID:         soundID,
		RepeatActive:    req.RepeatActive,
		OpenTigerTrade:  req.OpenTigerTrade,
		OpenVataga:      req.OpenVataga,
		LinkGroup:       linkGroup,
		Enabled:         enabled,
	}, ""
}

func validTgChartInterval(value string) bool {
	switch value {
	case "1m", "5m", "15m", "1h", "4h":
		return true
	}
	return false
}

func validLinkGroup(value string) bool {
	if value == "" {
		return true
	}
	if len(value) == 1 && value[0] >= 'A' && value[0] <= 'Z' {
		return true
	}
	n, err := strconv.Atoi(value)
	return err == nil && n >= 0 && n <= 11
}

func validSoundID(value string) bool {
	if value == "" {
		return true
	}
	if len(value) > 32 {
		return false
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func normalizeAssets(raw []string) []string {
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, s := range raw {
		asset := strings.ToUpper(strings.TrimSpace(s))
		if asset == "" {
			continue
		}
		if _, ok := seen[asset]; ok {
			continue
		}
		seen[asset] = struct{}{}
		out = append(out, asset)
	}
	return out
}

func (h *Handler) getCustomAlertCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, catalogResponse{
		Metrics:         custom.Metrics,
		Windows:         h.customLimits.WindowList(),
		Markets:         custom.Markets,
		Ops:             custom.Ops,
		OpDescriptions:  custom.OpDescriptions,
		Directions:      custom.Directions,
		SymbolLevel:     custom.SymbolLevelMetricNames(),
		DirectionMetric: custom.DirectionMetricNames(),
		Presets:         h.availablePresets(),
		ConditionsLimit: h.customLimits.ConditionsMax(),
		CooldownMinSec:  h.customAlertCooldownMin,
		MaxPerHour:      h.customAlertMaxPerHour,
		Incomplete:      h.incompleteWindows(r.Context()),
		BaseAssetsMax:   h.customAlertSymbolsMax,
		NameMaxLen:      h.customAlertNameMaxLen,
	})
}

func (h *Handler) incompleteWindows(ctx context.Context) map[string][]string {
	rows, err := h.customAlerts.ListCoverage(ctx)
	if err != nil {
		slog.Error("list window coverage", "error", err)
		return map[string][]string{}
	}
	out := make(map[string][]string)
	for _, c := range rows {
		if c.Incomplete {
			out[c.Market] = append(out[c.Market], c.Window)
		}
	}
	return out
}

func (h *Handler) availablePresets() []custom.Preset {
	out := make([]custom.Preset, 0, len(custom.Presets))
	for _, preset := range custom.Presets {
		ok := true
		for _, c := range preset.Conditions {
			if !custom.ValidMetric(c.Metric) {
				ok = false
				break
			}
			if custom.IsSymbolLevel(c.Metric) {
				continue
			}
			if !h.customLimits.ValidWindow(c.Window) {
				ok = false
				break
			}
			if c.Op == custom.OpRatioGreater && !h.customLimits.WindowSupportsRatio(c.Window) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, preset)
		}
	}
	return out
}

func (h *Handler) listCustomAlerts(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	items, err := h.customAlerts.ListByUser(r.Context(), userID)
	if err != nil {
		slog.Error("list custom alerts", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	out := make([]customAlertDTO, len(items))
	for i, a := range items {
		out[i] = toCustomAlertDTO(a)
	}

	writeJSON(w, http.StatusOK, customAlertListResponse{
		Items: out,
		Count: len(out),
	})
}

func (h *Handler) createCustomAlert(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	var req customAlertRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	alert, reason := h.validateCustomAlert(req)
	if reason != "" {
		writeError(w, http.StatusBadRequest, reason)
		return
	}
	alert.UserID = userID

	created, err := h.customAlerts.Insert(r.Context(), alert)
	if err != nil {
		slog.Error("insert custom alert", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	publishCustomUpserted(h.nc, created.ID)
	writeJSON(w, http.StatusCreated, toCustomAlertDTO(created))
}

func (h *Handler) updateCustomAlert(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req customAlertRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	alert, reason := h.validateCustomAlert(req)
	if reason != "" {
		writeError(w, http.StatusBadRequest, reason)
		return
	}

	updated, err := h.customAlerts.Update(r.Context(), id, userID, alert)
	if err != nil {
		if errors.Is(err, database.ErrCustomAlertNotFound) {
			writeError(w, http.StatusNotFound, "custom alert not found")
			return
		}
		slog.Error("update custom alert", "alert_id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	publishCustomUpserted(h.nc, updated.ID)
	writeJSON(w, http.StatusOK, toCustomAlertDTO(updated))
}

func (h *Handler) deleteCustomAlert(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	if err := h.customAlerts.Delete(r.Context(), id, userID); err != nil {
		if errors.Is(err, database.ErrCustomAlertNotFound) {
			writeError(w, http.StatusNotFound, "custom alert not found")
			return
		}
		slog.Error("delete custom alert", "alert_id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	publishCustomDeleted(h.nc, id)
	writeJSON(w, http.StatusNoContent, nil)
}

func publishCustomUpserted(nc *nats.Conn, id uuid.UUID) {
	data, err := json.Marshal(custom.UpsertEvent{AlertID: id})
	if err != nil {
		slog.Error("marshal custom upsert event", "error", err)
		return
	}
	if err := nc.Publish(custom.SubjectCustomUpsert, data); err != nil {
		slog.Error("publish custom upsert event", "alert_id", id, "error", err)
	}
}

func publishCustomDeleted(nc *nats.Conn, id uuid.UUID) {
	data, err := json.Marshal(custom.DeletedEvent{AlertID: id})
	if err != nil {
		slog.Error("marshal custom deleted event", "error", err)
		return
	}
	if err := nc.Publish(custom.SubjectCustomDeleted, data); err != nil {
		slog.Error("publish custom deleted event", "alert_id", id, "error", err)
	}
}
