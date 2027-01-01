package prefs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	"warden/services/alerts/internal/settingsclient"
)

const (
	Section                   = "alerts"
	SubjectSettingsUpdated    = "settings.updated"
	settingsEventKindDoc      = "doc"
	defaultAggtradeMinPercent = 1

	ChartPrice   = "price"
	ChartTrend   = "trend"
	ChartUptick  = "uptick"
	ChartDensity = "density"
)

type Group struct {
	TgEnabled bool
	Exchanges map[string]bool
}

type ChartPref struct {
	Enabled  bool   `json:"enabled"`
	Interval string `json:"interval"`
}

type Prefs struct {
	UserID             uuid.UUID
	TgEnabled          bool
	TrendTgEnabled     bool
	TwapEnabled        bool
	TwapTgEnabled      bool
	TwapMinNtlUsd      float64
	UptickTgEnabled    bool
	UptickIgnored      map[string]struct{}
	UptickVenues       map[string]struct{}
	Aggtrade           Group
	AggtradeMinVolUSD  float64
	AggtradeMinPercent float64
	AggtradeAssets     map[string]struct{}
	AggtradeIgnored    map[string]struct{}
	AggtradeMinBuyUSD  float64
	AggtradeMinSellUSD float64
	AggtradeMinTrades  float64
	Kline1m            Group
	Kline5m            Group
	KlineIgnored       map[string]struct{}
	TgCharts           map[string]ChartPref
}

type document struct {
	TgEnabled          bool                 `json:"tg_enabled"`
	TrendTgEnabled     bool                 `json:"trend_tg_enabled"`
	TwapEnabled        bool                 `json:"twap_enabled"`
	TwapTgEnabled      bool                 `json:"twap_tg_enabled"`
	TwapMinNtlUsd      float64              `json:"twap_min_ntl_usd"`
	UptickTgEnabled    bool                 `json:"uptick_tg_enabled"`
	UptickIgnored      []string             `json:"uptick_ignored_assets"`
	UptickVenues       *[]string            `json:"uptick_venues"`
	Aggtrade           map[string]bool      `json:"aggtrade"`
	AggtradeMinVolUSD  float64              `json:"aggtrade_min_volume_usd"`
	AggtradeMinPercent *float64             `json:"aggtrade_min_percent"`
	AggtradeAssets     []string             `json:"aggtrade_assets"`
	AggtradeIgnored    []string             `json:"aggtrade_ignored_assets"`
	AggtradeMinBuyUSD  float64              `json:"aggtrade_min_buy_volume_usd"`
	AggtradeMinSellUSD float64              `json:"aggtrade_min_sell_volume_usd"`
	AggtradeMinTrades  float64              `json:"aggtrade_min_trades"`
	Kline1m            map[string]bool      `json:"kline_1m"`
	Kline5m            map[string]bool      `json:"kline_5m"`
	KlineIgnored       []string             `json:"kline_ignored_assets"`
	TgCharts           map[string]ChartPref `json:"tg_charts"`
}

func toGroup(m map[string]bool) Group {
	g := Group{Exchanges: make(map[string]bool, len(m))}
	for k, v := range m {
		if k == "tg_enabled" {
			g.TgEnabled = v
			continue
		}
		g.Exchanges[k] = v
	}
	return g
}

type AggtradeEvent struct {
	Exchange   string
	BaseAsset  string
	NetVolume  float64
	BuyVolume  float64
	SellVolume float64
	Percent    float64
	Trades     int
}

func assetSet(assets []string) map[string]struct{} {
	set := make(map[string]struct{}, len(assets))
	for _, a := range assets {
		set[strings.ToUpper(a)] = struct{}{}
	}
	return set
}

func Parse(userID uuid.UUID, raw []byte) (Prefs, error) {
	var doc document
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&doc); err != nil {
		return Prefs{}, fmt.Errorf("decode alerts section: %w", err)
	}
	p := Prefs{
		UserID:             userID,
		TgEnabled:          doc.TgEnabled,
		TrendTgEnabled:     doc.TrendTgEnabled,
		TwapEnabled:        doc.TwapEnabled,
		TwapTgEnabled:      doc.TwapTgEnabled,
		TwapMinNtlUsd:      doc.TwapMinNtlUsd,
		UptickTgEnabled:    doc.UptickTgEnabled,
		UptickIgnored:      assetSet(doc.UptickIgnored),
		Aggtrade:           toGroup(doc.Aggtrade),
		AggtradeMinVolUSD:  doc.AggtradeMinVolUSD,
		AggtradeMinPercent: defaultAggtradeMinPercent,
		AggtradeAssets:     assetSet(doc.AggtradeAssets),
		AggtradeIgnored:    assetSet(doc.AggtradeIgnored),
		AggtradeMinBuyUSD:  doc.AggtradeMinBuyUSD,
		AggtradeMinSellUSD: doc.AggtradeMinSellUSD,
		AggtradeMinTrades:  doc.AggtradeMinTrades,
		Kline1m:            toGroup(doc.Kline1m),
		Kline5m:            toGroup(doc.Kline5m),
		KlineIgnored:       assetSet(doc.KlineIgnored),
		TgCharts:           doc.TgCharts,
	}
	if doc.UptickVenues != nil {
		p.UptickVenues = make(map[string]struct{}, len(*doc.UptickVenues))
		for _, v := range *doc.UptickVenues {
			p.UptickVenues[v] = struct{}{}
		}
	}
	if doc.AggtradeMinPercent != nil {
		p.AggtradeMinPercent = *doc.AggtradeMinPercent
	}
	return p, nil
}

type Cache struct {
	mu    sync.RWMutex
	users map[uuid.UUID]Prefs
}

func NewCache() *Cache {
	return &Cache{users: make(map[uuid.UUID]Prefs)}
}

func (c *Cache) Replace(all map[uuid.UUID]Prefs) {
	c.mu.Lock()
	c.users = all
	c.mu.Unlock()
}

func (c *Cache) Set(p Prefs) {
	c.mu.Lock()
	c.users[p.UserID] = p
	c.mu.Unlock()
}

func (c *Cache) Remove(userID uuid.UUID) {
	c.mu.Lock()
	delete(c.users, userID)
	c.mu.Unlock()
}

func (c *Cache) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.users)
}

func (c *Cache) Get(userID uuid.UUID) Prefs {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.users[userID]
}

func (c *Cache) Chart(userID uuid.UUID, section string) ChartPref {
	if c == nil {
		return ChartPref{}
	}
	return c.Get(userID).TgCharts[section]
}

func (c *Cache) collect(match func(Prefs) bool) []uuid.UUID {
	c.mu.RLock()
	var out []uuid.UUID
	for id, p := range c.users {
		if match(p) {
			out = append(out, id)
		}
	}
	c.mu.RUnlock()
	slices.SortFunc(out, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return out
}

func (c *Cache) AggtradeRecipients(ev AggtradeEvent) []uuid.UUID {
	upperAsset := strings.ToUpper(ev.BaseAsset)
	return c.collect(func(p Prefs) bool {
		if !p.Aggtrade.TgEnabled || !p.Aggtrade.Exchanges[ev.Exchange] {
			return false
		}
		if p.AggtradeMinVolUSD > ev.NetVolume || p.AggtradeMinPercent > ev.Percent {
			return false
		}
		if p.AggtradeMinBuyUSD > ev.BuyVolume || p.AggtradeMinSellUSD > ev.SellVolume || p.AggtradeMinTrades > float64(ev.Trades) {
			return false
		}
		if _, ignored := p.AggtradeIgnored[upperAsset]; ignored {
			return false
		}
		if len(p.AggtradeAssets) == 0 {
			return true
		}
		_, ok := p.AggtradeAssets[upperAsset]
		return ok
	})
}

func (c *Cache) KlineRecipients(interval, exchange, baseAsset string) []uuid.UUID {
	upperAsset := strings.ToUpper(baseAsset)
	return c.collect(func(p Prefs) bool {
		var g Group
		switch interval {
		case "kline_1m":
			g = p.Kline1m
		case "kline_5m":
			g = p.Kline5m
		default:
			return false
		}
		if !g.TgEnabled || !g.Exchanges[exchange] {
			return false
		}
		_, ignored := p.KlineIgnored[upperAsset]
		return !ignored
	})
}

func (c *Cache) TwapRecipients(amount float64) []uuid.UUID {
	return c.collect(func(p Prefs) bool {
		return p.TwapTgEnabled && p.TwapMinNtlUsd <= amount
	})
}

func (c *Cache) UptickRecipients(venue, baseAsset string) []uuid.UUID {
	upperAsset := strings.ToUpper(baseAsset)
	return c.collect(func(p Prefs) bool {
		if !p.UptickTgEnabled {
			return false
		}
		if p.UptickVenues != nil {
			if _, ok := p.UptickVenues[venue]; !ok {
				return false
			}
		}
		_, ignored := p.UptickIgnored[upperAsset]
		return !ignored
	})
}

type Syncer struct {
	mu            sync.Mutex
	client        *settingsclient.Client
	cache         *Cache
	retryInterval time.Duration
}

func NewSyncer(client *settingsclient.Client, cache *Cache, retryInterval time.Duration) *Syncer {
	return &Syncer{client: client, cache: cache, retryInterval: retryInterval}
}

func (s *Syncer) Load(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := s.client.ListSection(ctx, Section)
	if err != nil {
		return err
	}
	all := make(map[uuid.UUID]Prefs, len(raw))
	for id, data := range raw {
		p, err := Parse(id, data)
		if err != nil {
			slog.Error("alert prefs: skip invalid section", "user_id", id, "error", err)
			continue
		}
		all[id] = p
	}
	s.cache.Replace(all)
	return nil
}

func (s *Syncer) LoadWithRetry(ctx context.Context) error {
	for {
		err := s.Load(ctx)
		if err == nil {
			return nil
		}
		slog.Warn("alert prefs: initial load failed, retrying", "error", err, "retry_in", s.retryInterval)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.retryInterval):
		}
	}
}

func (s *Syncer) Refresh(ctx context.Context, userID uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, found, err := s.client.UserSection(ctx, userID, Section)
	if err != nil {
		return err
	}
	if !found {
		s.cache.Remove(userID)
		return nil
	}
	p, err := Parse(userID, raw)
	if err != nil {
		return err
	}
	s.cache.Set(p)
	return nil
}

func (s *Syncer) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	return nc.Subscribe(SubjectSettingsUpdated, func(msg *nats.Msg) {
		var evt struct {
			UserID   string   `json:"user_id"`
			Kind     string   `json:"kind"`
			Sections []string `json:"sections"`
		}
		if err := json.Unmarshal(msg.Data, &evt); err != nil || evt.Kind != settingsEventKindDoc || !slices.Contains(evt.Sections, Section) {
			return
		}
		userID, err := uuid.Parse(evt.UserID)
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), s.retryInterval)
		defer cancel()
		if err := s.Refresh(ctx, userID); err != nil {
			slog.Warn("alert prefs: refresh failed, will catch up on resync", "user_id", userID, "error", err)
		}
	})
}

func (s *Syncer) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.Load(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("alert prefs: resync failed", "error", err)
			}
		}
	}
}
