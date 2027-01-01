package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"warden/services/algo-detector/internal/database"
)

type seriesResponse struct {
	ID            string          `json:"id"`
	Pattern       string          `json:"pattern"`
	BaseAsset     string          `json:"base_asset"`
	Symbol        string          `json:"symbol"`
	Exchange      string          `json:"exchange"`
	MarketType    string          `json:"market_type"`
	Side          string          `json:"side"`
	IntervalSec   float64         `json:"interval_sec"`
	AvgNotional   float64         `json:"avg_notional"`
	TotalNotional float64         `json:"total_notional"`
	PrintsCount   int             `json:"prints_count"`
	Prints        json.RawMessage `json:"prints,omitempty"`
	FirstPrice    float64         `json:"first_price"`
	LastPrice     float64         `json:"last_price"`
	MovePct       float64         `json:"move_pct"`
	StartedAt     int64           `json:"started_at"`
	DetectedAt    *int64          `json:"detected_at,omitempty"`
	LastPrintAt   int64           `json:"last_print_at"`
	Active        bool            `json:"active"`
}

type SeriesHandler struct {
	repo       *database.SeriesRepo
	maxLimit   int
	maxSinceMs int64
}

func NewSeriesHandler(repo *database.SeriesRepo, maxLimit int, maxSinceHours int) *SeriesHandler {
	return &SeriesHandler{
		repo:       repo,
		maxLimit:   maxLimit,
		maxSinceMs: int64(maxSinceHours) * int64(time.Hour/time.Millisecond),
	}
}

func (h *SeriesHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/algo/series", h.getSeries)
}

func (h *SeriesHandler) getSeries(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	filter := database.SeriesFilter{
		Exchanges:   splitCSV(query.Get("exchanges")),
		MarketTypes: splitCSV(query.Get("market_types")),
		BaseAssets:  splitCSV(query.Get("base_assets")),
		ActiveOnly:  query.Get("status") == "active",
		Limit:       h.maxLimit,
		Since:       time.Now().Add(-time.Duration(h.maxSinceMs) * time.Millisecond),
	}

	if raw := query.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit <= 0 {
			http.Error(w, "invalid limit", http.StatusBadRequest)
			return
		}
		if limit < h.maxLimit {
			filter.Limit = limit
		}
	}

	if raw := query.Get("since"); raw != "" {
		since, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || since <= 0 {
			http.Error(w, "invalid since", http.StatusBadRequest)
			return
		}
		requested := time.UnixMilli(since)
		if requested.After(filter.Since) {
			filter.Since = requested
		}
	}

	rows, err := h.repo.List(r.Context(), filter)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	response := make([]seriesResponse, 0, len(rows))
	for _, row := range rows {
		var detectedAt *int64
		if row.DetectedAt != nil {
			ms := row.DetectedAt.UnixMilli()
			detectedAt = &ms
		}
		response = append(response, seriesResponse{
			ID:            row.SeriesID,
			Pattern:       row.Pattern,
			BaseAsset:     row.BaseAsset,
			Symbol:        row.Symbol,
			Exchange:      row.Exchange,
			MarketType:    row.MarketType,
			Side:          row.Side,
			IntervalSec:   row.IntervalSec,
			AvgNotional:   row.AvgNotional,
			TotalNotional: row.TotalNotional,
			PrintsCount:   row.PrintsCount,
			Prints:        row.Prints,
			FirstPrice:    row.FirstPrice,
			LastPrice:     row.LastPrice,
			MovePct:       row.MovePct,
			StartedAt:     row.StartedAt.UnixMilli(),
			DetectedAt:    detectedAt,
			LastPrintAt:   row.LastPrintAt.UnixMilli(),
			Active:        row.FinishedAt == nil,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
	}
}

func splitCSV(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}
