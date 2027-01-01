package api

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"warden/services/hyperliquid-twap/internal/hl"
)

type positionResponse struct {
	User          string   `json:"user"`
	Coin          string   `json:"coin"`
	HasOpen       bool     `json:"has_open"`
	Size          float64  `json:"size"`
	EntryPx       *float64 `json:"entry_px,omitempty"`
	UnrealizedPnl *float64 `json:"unrealized_pnl,omitempty"`
	PositionValue *float64 `json:"position_value,omitempty"`
	UpdatedAt     int64    `json:"updated_at"`
}

type positionsCacheEntry struct {
	state hl.ClearinghouseState
	at    time.Time
}

type positionsCache struct {
	hl     *hl.Client
	ttl    time.Duration
	mu     sync.Mutex
	values map[string]positionsCacheEntry
	flight map[string]chan struct{}
}

func newPositionsCache(client *hl.Client, ttl time.Duration) *positionsCache {
	return &positionsCache{
		hl:     client,
		ttl:    ttl,
		values: make(map[string]positionsCacheEntry),
		flight: make(map[string]chan struct{}),
	}
}

func (c *positionsCache) get(ctx context.Context, user string) (hl.ClearinghouseState, error) {
	user = strings.ToLower(user)
	c.mu.Lock()
	if entry, ok := c.values[user]; ok && time.Since(entry.at) < c.ttl {
		c.mu.Unlock()
		return entry.state, nil
	}
	if wait, ok := c.flight[user]; ok {
		c.mu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
			return hl.ClearinghouseState{}, ctx.Err()
		}
		c.mu.Lock()
		entry := c.values[user]
		c.mu.Unlock()
		return entry.state, nil
	}
	wait := make(chan struct{})
	c.flight[user] = wait
	c.mu.Unlock()

	state, err := c.hl.FetchClearinghouseState(ctx, user)

	c.mu.Lock()
	delete(c.flight, user)
	if err == nil {
		c.values[user] = positionsCacheEntry{state: state, at: time.Now()}
	}
	close(wait)
	c.mu.Unlock()
	return state, err
}

func (h *Handler) getUserPosition(w http.ResponseWriter, r *http.Request) {
	user := strings.ToLower(strings.TrimSpace(r.PathValue("user")))
	coin := strings.ToUpper(strings.TrimSpace(r.PathValue("coin")))
	if user == "" || coin == "" {
		http.Error(w, "user and coin are required", http.StatusBadRequest)
		return
	}

	state, err := h.positions.get(r.Context(), user)
	if err != nil {
		slog.Error("fetch clearinghouse state", "user", user, "error", err)
		http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
		return
	}

	resp := positionResponse{
		User:      user,
		Coin:      coin,
		UpdatedAt: time.Now().UnixMilli(),
	}
	for _, p := range state.AssetPositions {
		if !strings.EqualFold(p.Position.Coin, coin) {
			continue
		}
		size, err := strconv.ParseFloat(p.Position.Szi, 64)
		if err != nil {
			break
		}
		resp.Size = size
		resp.HasOpen = size != 0
		if v, err := strconv.ParseFloat(p.Position.EntryPx, 64); err == nil {
			resp.EntryPx = &v
		}
		if v, err := strconv.ParseFloat(p.Position.UnrealizedPnl, 64); err == nil {
			resp.UnrealizedPnl = &v
		}
		if v, err := strconv.ParseFloat(p.Position.PositionValue, 64); err == nil {
			resp.PositionValue = &v
		}
		break
	}

	writeJSON(w, resp)
}
