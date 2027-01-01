package api

import (
	"encoding/json"
	"net/http"
	"sort"
	"time"

	"warden/services/densities/internal/database"
)

type filterRequest struct {
	Filters            []database.DensityFilter `json:"filters"`
	MaxDistancePercent float64                  `json:"max_distance_percent"`
}

type clusterLevelResponse struct {
	Price      float64 `json:"price"`
	VolumeUSDT float64 `json:"volume_usdt"`
}

type densityResponse struct {
	Exchange        string                 `json:"exchange"`
	MarketType      string                 `json:"market_type"`
	Symbol          string                 `json:"symbol"`
	BaseAsset       string                 `json:"base_asset"`
	Side            string                 `json:"side"`
	Price           float64                `json:"price"`
	VolumeUSDT      float64                `json:"volume_usdt"`
	BaseSize        float64                `json:"base_size"`
	SizeClass       string                 `json:"size_class"`
	AvgLevelUSDT    float64                `json:"avg_level_usdt"`
	Ratio           float64                `json:"ratio"`
	Crossed1xAt     float64                `json:"crossed_1x_at"`
	Crossed2xAt     *float64               `json:"crossed_2x_at,omitempty"`
	Crossed3xAt     *float64               `json:"crossed_3x_at,omitempty"`
	Crossed4xAt     *float64               `json:"crossed_4x_at,omitempty"`
	Crossed5xAt     *float64               `json:"crossed_5x_at,omitempty"`
	Crossed6xAt     *float64               `json:"crossed_6x_at,omitempty"`
	Crossed7xAt     *float64               `json:"crossed_7x_at,omitempty"`
	Crossed8xAt     *float64               `json:"crossed_8x_at,omitempty"`
	Crossed9xAt     *float64               `json:"crossed_9x_at,omitempty"`
	Crossed10xAt    *float64               `json:"crossed_10x_at,omitempty"`
	MidPrice        float64                `json:"mid_price"`
	DistancePercent float64                `json:"distance_percent"`
	Kind            string                 `json:"kind,omitempty"`
	ClusterID       string                 `json:"cluster_id,omitempty"`
	PriceFrom       float64                `json:"price_from,omitempty"`
	PriceTo         float64                `json:"price_to,omitempty"`
	Levels          []clusterLevelResponse `json:"levels,omitempty"`
}

type baseSizeEntry struct {
	BaseAsset string  `json:"base_asset"`
	BaseSize  float64 `json:"base_size"`
}

type baseSizesResponse struct {
	Default           float64         `json:"default"`
	Overrides         []baseSizeEntry `json:"overrides"`
	IgnoredBaseAssets []string        `json:"ignored_base_assets"`
}

type Handler struct {
	densityRepo *database.DensityRepo
	baseSizes   baseSizesResponse
}

func NewHandler(densityRepo *database.DensityRepo, defaultBaseSize float64, symbolsMins map[string]float64, ignored []string) *Handler {
	entries := make([]baseSizeEntry, 0, len(symbolsMins))
	for asset, v := range symbolsMins {
		entries = append(entries, baseSizeEntry{BaseAsset: asset, BaseSize: v})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].BaseAsset < entries[j].BaseAsset })
	if ignored == nil {
		ignored = []string{}
	}
	return &Handler{
		densityRepo: densityRepo,
		baseSizes:   baseSizesResponse{Default: defaultBaseSize, Overrides: entries, IgnoredBaseAssets: ignored},
	}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/densities", h.densitiesFor(database.DensityModeV2))
	mux.HandleFunc("POST /api/v1/densities/v2", h.densitiesFor(database.DensityModeV2))
	mux.HandleFunc("POST /api/v1/densities/legacy", h.densitiesFor(database.DensityModeLegacy))
	mux.HandleFunc("GET /api/v1/densities/legacy/base-sizes", h.getBaseSizes)
}

func (h *Handler) getBaseSizes(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.baseSizes)
}

func (h *Handler) densitiesFor(mode string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h.getDensities(w, r, mode)
	}
}

func (h *Handler) getDensities(w http.ResponseWriter, r *http.Request, mode string) {
	var req filterRequest
	if r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
	}

	if req.MaxDistancePercent < 0 {
		http.Error(w, "max_distance_percent must be non-negative", http.StatusBadRequest)
		return
	}

	rows, err := h.densityRepo.GetConfirmedFiltered(r.Context(), mode, req.Filters, req.MaxDistancePercent)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	var clusters []database.ClusterRow
	if mode == database.DensityModeV2 {
		clusters, err = h.densityRepo.GetClustersFiltered(r.Context(), req.Filters, req.MaxDistancePercent)
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
	}

	result := make([]densityResponse, len(rows), len(rows)+len(clusters))
	for i, d := range rows {
		ratio := 0.0
		if d.AvgLevelUSDT > 0 {
			ratio = d.VolumeUSDT / d.AvgLevelUSDT
		}
		result[i] = densityResponse{
			Exchange:        d.Exchange,
			MarketType:      d.MarketType,
			Symbol:          d.Symbol,
			BaseAsset:       d.BaseAsset,
			Side:            d.Side,
			Price:           d.Price,
			VolumeUSDT:      d.VolumeUSDT,
			BaseSize:        d.BaseSize,
			SizeClass:       d.SizeClass,
			AvgLevelUSDT:    d.AvgLevelUSDT,
			Ratio:           ratio,
			Crossed1xAt:     float64(d.Crossed1xAt.Unix()),
			Crossed2xAt:     timeToFloatPtr(d.Crossed2xAt),
			Crossed3xAt:     timeToFloatPtr(d.Crossed3xAt),
			Crossed4xAt:     timeToFloatPtr(d.Crossed4xAt),
			Crossed5xAt:     timeToFloatPtr(d.Crossed5xAt),
			Crossed6xAt:     timeToFloatPtr(d.Crossed6xAt),
			Crossed7xAt:     timeToFloatPtr(d.Crossed7xAt),
			Crossed8xAt:     timeToFloatPtr(d.Crossed8xAt),
			Crossed9xAt:     timeToFloatPtr(d.Crossed9xAt),
			Crossed10xAt:    timeToFloatPtr(d.Crossed10xAt),
			MidPrice:        d.MidPrice,
			DistancePercent: d.DistancePercent,
		}
	}

	for _, c := range clusters {
		ratio := 0.0
		if c.AvgLevelUSDT > 0 {
			ratio = c.VolumeUSDT / c.AvgLevelUSDT
		}
		levels := make([]clusterLevelResponse, len(c.Levels))
		for i, l := range c.Levels {
			levels[i] = clusterLevelResponse{Price: l.Price, VolumeUSDT: l.VolumeUSDT}
		}
		result = append(result, densityResponse{
			Exchange:        c.Exchange,
			MarketType:      c.MarketType,
			Symbol:          c.Symbol,
			BaseAsset:       c.BaseAsset,
			Side:            c.Side,
			Price:           c.Price,
			VolumeUSDT:      c.VolumeUSDT,
			SizeClass:       c.SizeClass,
			AvgLevelUSDT:    c.AvgLevelUSDT,
			Ratio:           ratio,
			Crossed1xAt:     float64(c.FirstSeenAt.Unix()),
			MidPrice:        c.MidPrice,
			DistancePercent: c.DistancePercent,
			Kind:            "cluster",
			ClusterID:       c.ClusterID,
			PriceFrom:       c.PriceFrom,
			PriceTo:         c.PriceTo,
			Levels:          levels,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func timeToFloatPtr(t *time.Time) *float64 {
	if t == nil {
		return nil
	}
	v := float64(t.Unix())
	return &v
}
