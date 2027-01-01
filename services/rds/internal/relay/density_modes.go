package relay

import (
	"strconv"
	"sync"

	"warden/services/rds/internal/message"
)

type densityState struct {
	Side       string  `json:"side"`
	Price      float64 `json:"price"`
	Kind       string  `json:"kind"`
	ClusterID  string  `json:"cluster_id"`
	SizeClass  string  `json:"size_class"`
	BaseSize   float64 `json:"base_size"`
	VolumeUSDT float64 `json:"volume_usdt"`
}

func (d densityState) key(exchange, marketType, symbol string) string {
	if d.Kind == "cluster" {
		return exchange + ":" + marketType + ":" + symbol + ":cluster:" + d.ClusterID
	}
	return exchange + ":" + marketType + ":" + symbol + ":" + d.Side + ":" + strconv.FormatFloat(d.Price, 'f', -1, 64)
}

func (d densityState) state(exchange, marketType, baseAsset string) message.DensityState {
	return message.DensityState{
		Exchange:   exchange,
		MarketType: marketType,
		BaseAsset:  baseAsset,
		Kind:       d.Kind,
		SizeClass:  d.SizeClass,
		BaseSize:   d.BaseSize,
		VolumeUSDT: d.VolumeUSDT,
	}
}

type densityModes struct {
	mu   sync.Mutex
	last map[string]message.DensityState
}

func newDensityModes() *densityModes {
	return &densityModes{last: make(map[string]message.DensityState)}
}

func (t *densityModes) route(key, eventType string, now message.DensityState) *message.DensityRoute {
	t.mu.Lock()
	defer t.mu.Unlock()
	route := &message.DensityRoute{Now: now}
	if prev, known := t.last[key]; known {
		route.Prev = &prev
	}
	if eventType == "disappeared" {
		delete(t.last, key)
	} else {
		t.last[key] = now
	}
	return route
}
