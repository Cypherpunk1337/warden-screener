package custom

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	"warden/services/alerts/internal/database"
)

const (
	SubjectWindowAll     = "metrics.window.>"
	SubjectCustomUpsert  = "alerts.internal.custom.upserted"
	SubjectWindowDemand  = "metrics.internal.window.demand"
	SubjectCustomDeleted = "alerts.internal.custom.deleted"
)

type windowValues struct {
	VolumeUSD      float64 `json:"volume_usd"`
	BuyVolumeUSD   float64 `json:"buy_volume_usd"`
	SellVolumeUSD  float64 `json:"sell_volume_usd"`
	DeltaUSD       float64 `json:"delta_usd"`
	TradeCount     float64 `json:"trade_count"`
	MaxTradeUSD    float64 `json:"max_trade_usd"`
	MaxTradeSide   string  `json:"max_trade_side"`
	PriceChangePct float64 `json:"price_change_pct"`
	RangePct       float64 `json:"range_pct"`
	AvgVolumeUSD   float64 `json:"avg_volume_usd"`
	ExpectedVolume float64 `json:"expected_volume_usd"`
	ExpectedTrades float64 `json:"expected_trade_count"`
	Partial        bool    `json:"partial"`
	PartialMax     bool    `json:"partial_max"`
}

type snapshotItem struct {
	Symbol        string                  `json:"symbol"`
	BaseAsset     string                  `json:"base_asset"`
	Price         float64                 `json:"price"`
	Windows       map[string]windowValues `json:"windows"`
	Volume24hUSDT *float64                `json:"volume24h_usdt"`
	NATR1m30      *float64                `json:"natr_1m_30"`
	NATR5m14      *float64                `json:"natr_5m_14"`
	Correlation   *float64                `json:"correlation"`
	FundingRate   *float64                `json:"funding_rate"`
}

type snapshot struct {
	Exchange   string         `json:"exchange"`
	MarketType string         `json:"market_type"`
	Timestamp  int64          `json:"ts"`
	Items      []snapshotItem `json:"items"`
}

type UpsertEvent struct {
	AlertID uuid.UUID `json:"alert_id"`
}

type DeletedEvent struct {
	AlertID uuid.UUID `json:"alert_id"`
}

type TriggeredDetail struct {
	Metric      string  `json:"metric"`
	Label       string  `json:"label"`
	Window      string  `json:"window,omitempty"`
	WindowLabel string  `json:"window_label,omitempty"`
	Suffix      string  `json:"suffix"`
	Unit        string  `json:"unit"`
	Value       float64 `json:"value"`
	Ratio       float64 `json:"ratio,omitempty"`
	Side        string  `json:"side,omitempty"`
}

type TriggeredEvent struct {
	AlertID        uuid.UUID          `json:"alert_id"`
	EventID        uuid.UUID          `json:"event_id"`
	UserID         uuid.UUID          `json:"user_id"`
	Name           string             `json:"name"`
	Exchange       string             `json:"exchange"`
	Market         string             `json:"market"`
	Symbol         string             `json:"symbol"`
	BaseAsset      string             `json:"base_asset"`
	Price          float64            `json:"price"`
	Values         map[string]float64 `json:"values"`
	Ratios         map[string]float64 `json:"ratios,omitempty"`
	Sides          map[string]string  `json:"sides,omitempty"`
	Details        []TriggeredDetail  `json:"details,omitempty"`
	SoundID        string             `json:"sound_id,omitempty"`
	OpenTigerTrade bool               `json:"open_tigertrade,omitempty"`
	OpenVataga     bool               `json:"open_vataga,omitempty"`
	LinkGroup      string             `json:"tigertrade_link_group,omitempty"`
	TriggeredAt    time.Time          `json:"triggered_at"`
}

type stateKey struct {
	ruleID uuid.UUID
	symbol string
}

type ruleState struct {
	active    bool
	lastFired time.Time
}

type rateState struct {
	windowStart time.Time
	count       int
	muted       bool
}

type Engine struct {
	repo   *database.CustomAlertsRepo
	store  *Store
	nc     *nats.Conn
	sink   *Notifier
	limits *Limits

	mu             sync.Mutex
	state          map[stateKey]*ruleState
	warned         map[string]struct{}
	rates          map[uuid.UUID]*rateState
	maxPerHr       int
	coverage       map[string]map[string]bool
	demandInterval time.Duration
}

func NewEngine(repo *database.CustomAlertsRepo, nc *nats.Conn, sink *Notifier, limits *Limits, maxPerHour int, demandInterval time.Duration) *Engine {
	return &Engine{
		repo:           repo,
		store:          NewStore(),
		nc:             nc,
		sink:           sink,
		limits:         limits,
		state:          make(map[stateKey]*ruleState),
		warned:         make(map[string]struct{}),
		rates:          make(map[uuid.UUID]*rateState),
		maxPerHr:       maxPerHour,
		coverage:       make(map[string]map[string]bool),
		demandInterval: demandInterval,
	}
}

func (e *Engine) allowRate(rule *Rule, now time.Time) (bool, bool) {
	if e.maxPerHr <= 0 {
		return true, false
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	st := e.rates[rule.Alert.ID]
	if st == nil || now.Sub(st.windowStart) >= time.Hour {
		e.rates[rule.Alert.ID] = &rateState{windowStart: now, count: 1}
		return true, false
	}

	st.count++
	if st.count <= e.maxPerHr {
		return true, false
	}
	if st.muted {
		return false, false
	}
	st.muted = true
	return false, true
}

func (e *Engine) trackCoverage(snap snapshot) {
	if len(snap.Items) == 0 {
		return
	}
	market := snap.Exchange + ":" + snap.MarketType

	incomplete := make(map[string]bool)
	for _, item := range snap.Items {
		for window, values := range item.Windows {
			if values.Partial {
				incomplete[window] = true
			}
		}
	}

	e.mu.Lock()
	e.coverage[market] = incomplete
	e.mu.Unlock()
}

func (e *Engine) flushCoverage(ctx context.Context) {
	e.mu.Lock()
	rows := make([]database.WindowCoverage, 0)
	for market, windows := range e.coverage {
		for _, spec := range e.limits.WindowList() {
			rows = append(rows, database.WindowCoverage{
				Market:     market,
				Window:     spec.Window,
				Incomplete: windows[spec.Window],
			})
		}
	}
	e.mu.Unlock()

	if len(rows) == 0 {
		return
	}
	saveCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := e.repo.SaveCoverage(saveCtx, rows); err != nil {
		slog.Error("custom alerts: сохранение покрытия окон не удалось", "error", err)
	}
}

func (e *Engine) warnMissingWindows(snap snapshot) {
	if e.limits == nil || len(snap.Items) == 0 {
		return
	}
	market := snap.Exchange + ":" + snap.MarketType

	e.mu.Lock()
	defer e.mu.Unlock()
	if _, done := e.warned[market]; done {
		return
	}
	e.warned[market] = struct{}{}

	present := snap.Items[0].Windows
	var missing []string
	for _, spec := range e.limits.WindowList() {
		if _, ok := present[spec.Window]; !ok {
			missing = append(missing, spec.Window)
		}
	}
	if len(missing) > 0 {
		slog.Error("custom alerts: окна настроены в alerts, но не приходят из metrics — правила на них не сработают",
			"market", market, "missing", missing)
	}
}

func (e *Engine) Run(ctx context.Context) error {
	alerts, err := e.repo.ListEnabled(ctx)
	if err != nil {
		return fmt.Errorf("load custom alerts: %w", err)
	}
	e.store.Load(alerts)
	slog.Info("custom alerts loaded", "count", e.store.Count())

	subWindow, err := e.nc.Subscribe(SubjectWindowAll, e.handleWindow)
	if err != nil {
		return fmt.Errorf("subscribe %s: %w", SubjectWindowAll, err)
	}
	defer subWindow.Unsubscribe()

	subUpsert, err := e.nc.Subscribe(SubjectCustomUpsert, e.handleUpsert)
	if err != nil {
		return fmt.Errorf("subscribe %s: %w", SubjectCustomUpsert, err)
	}
	defer subUpsert.Unsubscribe()

	subDeleted, err := e.nc.Subscribe(SubjectCustomDeleted, e.handleDeleted)
	if err != nil {
		return fmt.Errorf("subscribe %s: %w", SubjectCustomDeleted, err)
	}
	defer subDeleted.Unsubscribe()

	go e.pruneLoop(ctx)
	go e.coverageLoop(ctx)
	go e.demandLoop(ctx)

	<-ctx.Done()
	return nil
}

func (e *Engine) handleUpsert(msg *nats.Msg) {
	var ev UpsertEvent
	if err := json.Unmarshal(msg.Data, &ev); err != nil {
		slog.Error("custom alerts: unmarshal upsert failed", "error", err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	alerts, err := e.repo.ListEnabled(ctx)
	if err != nil {
		slog.Error("custom alerts: reload failed", "error", err)
		return
	}
	e.store.Load(alerts)
	e.forgetRule(ev.AlertID)
	slog.Info("custom alerts reloaded", "count", e.store.Count(), "alert_id", ev.AlertID)
}

func (e *Engine) handleDeleted(msg *nats.Msg) {
	var ev DeletedEvent
	if err := json.Unmarshal(msg.Data, &ev); err != nil {
		slog.Error("custom alerts: unmarshal deleted failed", "error", err)
		return
	}
	e.store.Remove(ev.AlertID)
	e.forgetRule(ev.AlertID)
}

func (e *Engine) forgetRule(id uuid.UUID) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for key := range e.state {
		if key.ruleID == id {
			delete(e.state, key)
		}
	}
}

func (e *Engine) coverageLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.flushCoverage(ctx)
		}
	}
}

func (e *Engine) pruneLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cutoff := time.Now().Add(-6 * time.Hour)
			e.mu.Lock()
			for key, st := range e.state {
				if !st.active && st.lastFired.Before(cutoff) {
					delete(e.state, key)
				}
			}
			e.mu.Unlock()

		}
	}
}

func (e *Engine) handleWindow(msg *nats.Msg) {
	var snap snapshot
	if err := decodeSnapshot(msg.Data, &snap); err != nil {
		slog.Warn("custom alerts: unmarshal window snapshot failed", "subject", msg.Subject, "error", err)
		return
	}

	e.warnMissingWindows(snap)
	e.trackCoverage(snap)

	market := snap.Exchange + ":" + snap.MarketType
	now := time.Now()

	for _, item := range snap.Items {
		rules := e.store.Match(market, item.BaseAsset)
		if len(rules) == 0 {
			continue
		}
		for _, rule := range rules {
			values, ratios, sides, ok := evaluate(rule, item)
			if !e.transition(rule, item.Symbol, ok, now) {
				continue
			}
			go e.fire(rule, snap, item, values, ratios, sides)
		}
	}
}

func (e *Engine) transition(rule *Rule, symbol string, met bool, now time.Time) bool {
	key := stateKey{ruleID: rule.Alert.ID, symbol: symbol}

	e.mu.Lock()
	defer e.mu.Unlock()

	st := e.state[key]
	if st == nil {
		st = &ruleState{}
		e.state[key] = st
	}

	if !met {
		st.active = false
		return false
	}
	if st.active && !rule.Alert.RepeatActive {
		return false
	}

	st.active = true
	if !st.lastFired.IsZero() && now.Sub(st.lastFired) < time.Duration(rule.Alert.CooldownSec)*time.Second {
		return false
	}
	st.lastFired = now
	return true
}

func (e *Engine) notifyMuted(rule *Rule) {
	slog.Warn("custom alerts: правило приостановлено на час", "alert_id", rule.Alert.ID,
		"name", rule.Alert.Name, "limit", e.maxPerHr)

	payload := map[string]any{
		"alert_id": rule.Alert.ID,
		"user_id":  rule.Alert.UserID,
		"name":     rule.Alert.Name,
		"kind":     "muted",
		"limit":    e.maxPerHr,
	}
	if data, err := json.Marshal(payload); err == nil {
		if err := e.nc.Publish("customalert.muted", data); err != nil {
			slog.Error("custom alerts: publish muted failed", "error", err)
		}
	}

	if rule.Alert.TelegramEnabled && e.sink != nil {
		e.sink.SendMuted(rule.Alert, e.maxPerHr)
	}
}

func (e *Engine) fire(rule *Rule, snap snapshot, item snapshotItem, values, ratios map[string]float64, sides map[string]string) {
	firedAt := time.Now().UTC()

	triggered := TriggeredEvent{
		AlertID:        rule.Alert.ID,
		EventID:        uuid.New(),
		UserID:         rule.Alert.UserID,
		Name:           rule.Alert.Name,
		SoundID:        rule.Alert.SoundID,
		OpenTigerTrade: rule.Alert.OpenTigerTrade,
		OpenVataga:     rule.Alert.OpenVataga,
		LinkGroup:      rule.Alert.LinkGroup,
		Exchange:       snap.Exchange,
		Market:         snap.MarketType,
		Symbol:         item.Symbol,
		BaseAsset:      item.BaseAsset,
		Price:          item.Price,
		Values:         values,
		Ratios:         ratios,
		Sides:          sides,
		Details:        buildDetails(rule, values, ratios, sides),
		TriggeredAt:    firedAt,
	}

	data, err := json.Marshal(triggered)
	if err != nil {
		slog.Error("custom alerts: marshal triggered failed", "error", err)
		return
	}

	subject := fmt.Sprintf("customalert.triggered.%s.%s", snap.Exchange, snap.MarketType)
	if err := e.nc.Publish(subject, data); err != nil {
		slog.Error("custom alerts: publish failed", "subject", subject, "error", err)
	}

	slog.Info("custom alert triggered", "alert_id", rule.Alert.ID, "symbol", item.Symbol, "market", snap.Exchange+":"+snap.MarketType)

	if rule.Alert.TelegramEnabled && e.sink != nil {
		e.sink.Send(rule.Alert, triggered)
	}
}

func evaluate(rule *Rule, item snapshotItem) (map[string]float64, map[string]float64, map[string]string, bool) {
	if rule.Alert.MinVolume24hUSD > 0 {
		if item.Volume24hUSDT == nil || *item.Volume24hUSDT < rule.Alert.MinVolume24hUSD {
			return nil, nil, nil, false
		}
	}

	values := make(map[string]float64, len(rule.Alert.Conditions))
	ratios := make(map[string]float64)
	sides := make(map[string]string)
	anyMet := false

	for _, cond := range rule.Alert.Conditions {
		if IsSymbolLevel(cond.Metric) {
			actual, ok := symbolMetricValue(item, cond.Metric)
			if !ok {
				if rule.Alert.Logic == LogicAll {
					return nil, nil, nil, false
				}
				continue
			}
			values[cond.Metric] = actual
			if compare(cond, actual) {
				anyMet = true
				continue
			}
			if rule.Alert.Logic == LogicAll {
				return nil, nil, nil, false
			}
			continue
		}

		w, ok := item.Windows[cond.Window]
		if !ok {
			if rule.Alert.Logic == LogicAll {
				return nil, nil, nil, false
			}
			continue
		}

		unavailable := (w.Partial && TradeDerived(cond.Metric)) ||
			(w.PartialMax && cond.Metric == MetricMaxTradeUSD)
		if unavailable {
			if rule.Alert.Logic == LogicAll {
				return nil, nil, nil, false
			}
			continue
		}

		key := cond.Metric + "_" + cond.Window
		actual := metricValue(w, cond.Metric)
		values[key] = actual

		if cond.Metric == MetricMaxTradeUSD && w.MaxTradeSide != "" {
			sides[key] = w.MaxTradeSide
		}

		expected, hasExpected := expectedFor(cond, w)
		if cond.Op == OpRatioGreater {
			if !hasExpected {
				if rule.Alert.Logic == LogicAll {
					return nil, nil, nil, false
				}
				continue
			}
			ratios[key] = actual / expected
		}

		met := compareWithExpected(cond, actual, expected, hasExpected) &&
			directionMatches(cond.Direction, w.PriceChangePct)
		if met {
			anyMet = true
			continue
		}
		if rule.Alert.Logic == LogicAll {
			return nil, nil, nil, false
		}
	}

	if len(ratios) == 0 {
		ratios = nil
	}
	if len(sides) == 0 {
		sides = nil
	}
	if rule.Alert.Logic == LogicAny {
		return values, ratios, sides, anyMet
	}
	return values, ratios, sides, len(rule.Alert.Conditions) > 0
}

func expectedFor(cond database.CustomCondition, w windowValues) (float64, bool) {
	if cond.Metric == MetricTradeCount {
		if w.ExpectedTrades > 0 {
			return w.ExpectedTrades, true
		}
		return 0, false
	}
	if w.ExpectedVolume > 0 {
		return w.ExpectedVolume, true
	}
	return 0, false
}

func buildDetails(rule *Rule, values, ratios map[string]float64, sides map[string]string) []TriggeredDetail {
	out := make([]TriggeredDetail, 0, len(rule.Alert.Conditions))
	seen := make(map[string]struct{}, len(rule.Alert.Conditions))

	for _, cond := range rule.Alert.Conditions {
		key := cond.Metric
		windowLabel := ""
		if !IsSymbolLevel(cond.Metric) {
			key = cond.Metric + "_" + cond.Window
			windowLabel = WindowShortLabel(cond.Window)
		}
		if _, ok := seen[key]; ok {
			continue
		}
		value, ok := values[key]
		if !ok {
			continue
		}
		seen[key] = struct{}{}

		spec, _ := MetricByName(cond.Metric)
		out = append(out, TriggeredDetail{
			Metric:      cond.Metric,
			Label:       spec.ShortLabel,
			Window:      cond.Window,
			WindowLabel: windowLabel,
			Suffix:      spec.ValueSuffix,
			Unit:        spec.Unit,
			Value:       value,
			Ratio:       ratios[key],
			Side:        sides[key],
		})
	}
	return out
}

func directionMatches(direction string, priceChangePct float64) bool {
	switch direction {
	case DirectionUp:
		return priceChangePct > 0
	case DirectionDown:
		return priceChangePct < 0
	}
	return true
}

func compareWithExpected(cond database.CustomCondition, actual, expected float64, hasExpected bool) bool {
	if cond.Op == OpRatioGreater {
		if !hasExpected || expected <= 0 {
			return false
		}
		return actual > expected*cond.Value
	}
	return compare(cond, actual)
}

func compare(cond database.CustomCondition, actual float64) bool {
	switch cond.Op {
	case OpGreater:
		return actual > cond.Value
	case OpLess:
		return actual < cond.Value
	case OpRiseGreater:
		return actual > cond.Value
	case OpFallGreater:
		return actual < -cond.Value
	case OpMoveGreater:
		return math.Abs(actual) > cond.Value
	case OpRatioGreater:
		return false
	}
	return false
}

func metricValue(w windowValues, metric string) float64 {
	switch metric {
	case MetricVolumeUSD:
		return w.VolumeUSD
	case MetricBuyVolumeUSD:
		return w.BuyVolumeUSD
	case MetricSellVolumeUSD:
		return w.SellVolumeUSD
	case MetricDeltaUSD:
		return w.DeltaUSD
	case MetricTradeCount:
		return w.TradeCount
	case MetricMaxTradeUSD:
		return w.MaxTradeUSD
	case MetricPriceChangePct:
		return w.PriceChangePct
	case MetricRangePct:
		return w.RangePct
	case MetricAvgVolumeUSD:
		return w.AvgVolumeUSD
	}
	return 0
}

func symbolMetricValue(item snapshotItem, metric string) (float64, bool) {
	switch metric {
	case MetricNATR1m30:
		if item.NATR1m30 == nil {
			return 0, false
		}
		return *item.NATR1m30, true
	case MetricNATR5m14:
		if item.NATR5m14 == nil {
			return 0, false
		}
		return *item.NATR5m14, true
	case MetricCorrelation:
		if item.Correlation == nil {
			return 0, false
		}
		return *item.Correlation, true
	case MetricFundingRate:
		if item.FundingRate == nil {
			return 0, false
		}
		return *item.FundingRate, true
	}
	return 0, false
}

func WindowSeconds(raw string) (int, error) {
	if len(raw) < 2 {
		return 0, fmt.Errorf("invalid window %q", raw)
	}
	unit := raw[len(raw)-1]
	value, err := strconv.Atoi(raw[:len(raw)-1])
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("invalid window %q", raw)
	}
	switch unit {
	case 's':
		return value, nil
	case 'm':
		return value * 60, nil
	case 'h':
		return value * 3600, nil
	}
	return 0, fmt.Errorf("invalid window unit in %q", raw)
}

func SplitMarket(market string) (string, string, bool) {
	parts := strings.Split(market, ":")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func (e *Engine) demandLoop(ctx context.Context) {
	e.publishDemand()
	ticker := time.NewTicker(e.demandInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.publishDemand()
		}
	}
}

func (e *Engine) publishDemand() {
	payload, err := json.Marshal(struct {
		Markets map[string][]string `json:"markets"`
	}{Markets: e.store.Demand()})
	if err != nil {
		slog.Error("custom alerts: marshal window demand failed", "error", err)
		return
	}
	if err := e.nc.Publish(SubjectWindowDemand, payload); err != nil {
		slog.Error("custom alerts: publish window demand failed", "error", err)
	}
}
