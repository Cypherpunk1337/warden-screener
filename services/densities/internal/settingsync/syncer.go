package settingsync

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"

	"warden/services/densities/internal/database"
	"warden/services/densities/internal/notifier"
)

const (
	Section                = "densities"
	SubjectSettingsUpdated = "settings.updated"
	settingsEventKindDoc   = "doc"
)

type legacyDoc struct {
	TgEnabled            bool                             `json:"tg_enabled"`
	BaseTierTgEnabled    bool                             `json:"base_tier_tg_enabled"`
	Tier1TgEnabled       bool                             `json:"tier_1_tg_enabled"`
	Tier2TgEnabled       bool                             `json:"tier_2_tg_enabled"`
	ApproachTgEnabled    bool                             `json:"approach_tg_enabled"`
	ErosionTgEnabled     bool                             `json:"erosion_tg_enabled"`
	BaseTierVisible      bool                             `json:"base_tier_visible"`
	Tier1Visible         bool                             `json:"tier_1_visible"`
	Tier2Visible         bool                             `json:"tier_2_visible"`
	Tier1Multiplier      float64                          `json:"tier_1_multiplier"`
	Tier2Multiplier      float64                          `json:"tier_2_multiplier"`
	SelectedExchanges    []string                         `json:"selected_exchanges"`
	MinSizes             map[string]float64               `json:"min_sizes"`
	Overrides            []database.DensitySymbolOverride `json:"overrides"`
	DistanceLimitPercent float64                          `json:"distance_limit_percent"`
	MinLifetimeSeconds   int                              `json:"min_lifetime_seconds"`
	Colors               map[string]string                `json:"colors"`
	DensitiesPerSide     int                              `json:"densities_per_side"`
}

type v2Doc struct {
	TgEnabled            bool              `json:"tg_enabled"`
	SmallTgEnabled       bool              `json:"small_tg_enabled"`
	MediumTgEnabled      bool              `json:"medium_tg_enabled"`
	LargeTgEnabled       bool              `json:"large_tg_enabled"`
	ApproachTgEnabled    bool              `json:"approach_tg_enabled"`
	ErosionTgEnabled     bool              `json:"erosion_tg_enabled"`
	SmallVisible         bool              `json:"small_visible"`
	MediumVisible        bool              `json:"medium_visible"`
	LargeVisible         bool              `json:"large_visible"`
	SelectedExchanges    []string          `json:"selected_exchanges"`
	HiddenAssets         []string          `json:"hidden_assets"`
	MinSize              float64           `json:"min_size"`
	DistanceLimitPercent float64           `json:"distance_limit_percent"`
	MinLifetimeSeconds   int               `json:"min_lifetime_seconds"`
	Colors               map[string]string `json:"colors"`
	DensitiesPerSide     int               `json:"densities_per_side"`
}

type sectionDoc struct {
	Mode   string     `json:"mode"`
	Legacy *legacyDoc `json:"legacy"`
	V2     *v2Doc     `json:"v2"`
}

func Parse(userID uuid.UUID, raw []byte) (notifier.UserEntry, error) {
	var probe struct {
		Mode   string          `json:"mode"`
		Legacy json.RawMessage `json:"legacy"`
		V2     json.RawMessage `json:"v2"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return notifier.UserEntry{}, fmt.Errorf("decode densities section: %w", err)
	}
	doc := sectionDoc{Mode: probe.Mode}
	if len(probe.Legacy) > 0 && string(probe.Legacy) != "null" {
		legacy := legacyDoc{
			BaseTierVisible: true, Tier1Visible: true, Tier2Visible: true,
			Tier1Multiplier: notifier.DefaultTier1Multiplier, Tier2Multiplier: notifier.DefaultTier2Multiplier,
			DistanceLimitPercent: notifier.DefaultDistanceLimitPercent, MinLifetimeSeconds: notifier.DefaultMinLifetimeSeconds,
			DensitiesPerSide: notifier.DefaultDensitiesPerSide,
		}
		if err := json.Unmarshal(probe.Legacy, &legacy); err != nil {
			return notifier.UserEntry{}, fmt.Errorf("decode densities legacy: %w", err)
		}
		doc.Legacy = &legacy
	}
	if len(probe.V2) > 0 && string(probe.V2) != "null" {
		v2 := v2Doc{
			SmallVisible: true, MediumVisible: true, LargeVisible: true,
			DistanceLimitPercent: notifier.DefaultDistanceLimitPercent, MinLifetimeSeconds: notifier.DefaultMinLifetimeSeconds,
			DensitiesPerSide: notifier.DefaultDensitiesPerSide,
		}
		if err := json.Unmarshal(probe.V2, &v2); err != nil {
			return notifier.UserEntry{}, fmt.Errorf("decode densities v2: %w", err)
		}
		doc.V2 = &v2
	}
	out := notifier.UserEntry{UserID: userID}
	if doc.Mode == database.DensityModeLegacy || doc.Mode == database.DensityModeV2 {
		out.Mode = doc.Mode
	}
	if l := doc.Legacy; l != nil {
		out.Legacy = &database.LegacyDensitySettings{
			UserID: userID, TgEnabled: l.TgEnabled,
			BaseTierTgEnabled: l.BaseTierTgEnabled, Tier1TgEnabled: l.Tier1TgEnabled, Tier2TgEnabled: l.Tier2TgEnabled,
			ApproachTgEnabled: l.ApproachTgEnabled, ErosionTgEnabled: l.ErosionTgEnabled,
			BaseTierVisible: l.BaseTierVisible, Tier1Visible: l.Tier1Visible, Tier2Visible: l.Tier2Visible,
			Tier1Multiplier: l.Tier1Multiplier, Tier2Multiplier: l.Tier2Multiplier,
			SelectedExchanges: l.SelectedExchanges, MinSizes: l.MinSizes, Overrides: l.Overrides,
			DistanceLimitPercent: l.DistanceLimitPercent, MinLifetimeSeconds: l.MinLifetimeSeconds,
			Colors: l.Colors, DensitiesPerSide: l.DensitiesPerSide,
		}
	}
	if v := doc.V2; v != nil {
		out.V2 = &database.V2DensitySettings{
			UserID: userID, TgEnabled: v.TgEnabled,
			SmallTgEnabled: v.SmallTgEnabled, MediumTgEnabled: v.MediumTgEnabled, LargeTgEnabled: v.LargeTgEnabled,
			ApproachTgEnabled: v.ApproachTgEnabled, ErosionTgEnabled: v.ErosionTgEnabled,
			SmallVisible: v.SmallVisible, MediumVisible: v.MediumVisible, LargeVisible: v.LargeVisible,
			SelectedExchanges: v.SelectedExchanges, HiddenAssets: v.HiddenAssets, MinSize: v.MinSize,
			DistanceLimitPercent: v.DistanceLimitPercent, MinLifetimeSeconds: v.MinLifetimeSeconds,
			Colors: v.Colors, DensitiesPerSide: v.DensitiesPerSide,
		}
	}
	return out, nil
}

type Syncer struct {
	mu            sync.Mutex
	client        *Client
	cache         *notifier.Cache
	retryInterval time.Duration
}

func NewSyncer(client *Client, cache *notifier.Cache, retryInterval time.Duration) *Syncer {
	return &Syncer{client: client, cache: cache, retryInterval: retryInterval}
}

func (s *Syncer) fetchAll(ctx context.Context) ([]notifier.UserEntry, error) {
	raw, err := s.client.ListSection(ctx, Section)
	if err != nil {
		return nil, err
	}
	entries := make([]notifier.UserEntry, 0, len(raw))
	for id, data := range raw {
		u, err := Parse(id, data)
		if err != nil {
			slog.Error("density settings: skip invalid section", "user_id", id, "error", err)
			continue
		}
		entries = append(entries, u)
	}
	return entries, nil
}

func (s *Syncer) Load(ctx context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := s.fetchAll(ctx)
	if err != nil {
		return 0, err
	}
	modes := make(map[uuid.UUID]string, len(entries))
	var legacy []database.LegacyDensitySettings
	var v2 []database.V2DensitySettings
	for _, u := range entries {
		if u.Mode != "" {
			modes[u.UserID] = u.Mode
		}
		if u.Legacy != nil {
			legacy = append(legacy, *u.Legacy)
		}
		if u.V2 != nil {
			v2 = append(v2, *u.V2)
		}
	}
	s.cache.Load(modes, legacy, v2)
	return len(entries), nil
}

func (s *Syncer) Resync(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := s.fetchAll(ctx)
	if err != nil {
		return err
	}
	s.cache.Reconcile(entries, time.Now())
	return nil
}

func (s *Syncer) LoadWithRetry(ctx context.Context) (int, error) {
	for {
		n, err := s.Load(ctx)
		if err == nil {
			return n, nil
		}
		slog.Warn("density settings: initial load failed, retrying", "error", err, "retry_in", s.retryInterval)
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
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
		s.cache.SetUser(notifier.UserEntry{UserID: userID}, time.Now())
		return nil
	}
	u, err := Parse(userID, raw)
	if err != nil {
		return err
	}
	s.cache.SetUser(u, time.Now())
	return nil
}

func (s *Syncer) Subscribe(nc *nats.Conn) (*nats.Subscription, error) {
	return nc.Subscribe(SubjectSettingsUpdated, func(msg *nats.Msg) {
		s.HandleEvent(msg.Data)
	})
}

func (s *Syncer) HandleEvent(data []byte) {
	var evt struct {
		UserID   string   `json:"user_id"`
		Kind     string   `json:"kind"`
		Sections []string `json:"sections"`
	}
	if err := json.Unmarshal(data, &evt); err != nil || evt.Kind != settingsEventKindDoc || !slices.Contains(evt.Sections, Section) {
		return
	}
	userID, err := uuid.Parse(evt.UserID)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.retryInterval)
	defer cancel()
	if err := s.Refresh(ctx, userID); err != nil {
		slog.Warn("density settings: refresh failed, will catch up on resync", "user_id", userID, "error", err)
	}
}

func (s *Syncer) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.Resync(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("density settings: resync failed", "error", err)
			}
		}
	}
}
