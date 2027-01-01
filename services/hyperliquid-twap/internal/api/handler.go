package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"warden/services/hyperliquid-twap/internal/database"
	"warden/services/hyperliquid-twap/internal/hl"
)

const (
	defaultLimit = 50
	maxLimit     = 500
)

type twapResponse struct {
	TwapID              int64   `json:"twap_id"`
	Hash                string  `json:"hash"`
	User                string  `json:"user"`
	Coin                string  `json:"coin"`
	MarketType          string  `json:"market_type"`
	Side                string  `json:"side"`
	Sz                  float64 `json:"sz"`
	Minutes             int     `json:"minutes"`
	Randomize           bool    `json:"randomize"`
	ReduceOnly          bool    `json:"reduce_only"`
	StartedAt           int64   `json:"started_at"`
	ExecutedSz          float64 `json:"executed_sz"`
	ExecutedNtl         float64 `json:"executed_ntl"`
	TotalNtlAtDetect    float64 `json:"total_ntl_at_detect"`
	Status              string  `json:"status"`
	Description         string  `json:"description,omitempty"`
	PublishedMilestones []int   `json:"published_milestones"`
	DetectedAt          int64   `json:"detected_at"`
	LastSeenAt          int64   `json:"last_seen_at"`
	FinalizedAt         *int64  `json:"finalized_at,omitempty"`
}

type sliceFillResponse struct {
	TwapID int64   `json:"twap_id"`
	Time   int64   `json:"time"`
	Px     float64 `json:"px"`
	Sz     float64 `json:"sz"`
	Side   string  `json:"side"`
	Dir    string  `json:"dir"`
	Oid    int64   `json:"oid"`
	Tid    int64   `json:"tid"`
	Hash   string  `json:"hash,omitempty"`
}

type Handler struct {
	repo      *database.Repo
	positions *positionsCache
}

func NewHandler(repo *database.Repo, hlClient *hl.Client, positionTTL time.Duration) *Handler {
	return &Handler{
		repo:      repo,
		positions: newPositionsCache(hlClient, positionTTL),
	}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/twaps", h.listTwaps)
	mux.HandleFunc("GET /api/v1/twaps/{twap_id}", h.getTwap)
	mux.HandleFunc("GET /api/v1/twaps/{twap_id}/slices", h.getTwapSlices)
	mux.HandleFunc("GET /api/v1/twaps/users/{user}/positions/{coin}", h.getUserPosition)
}

func (h *Handler) listTwaps(w http.ResponseWriter, r *http.Request) {
	var filter database.TwapFilter

	q := r.URL.Query()
	if v := q.Get("coin"); v != "" {
		filter.Coin = &v
	}
	if v := q.Get("user"); v != "" {
		filter.User = &v
	}
	if v := q.Get("status"); v != "" {
		statuses := splitCSV(v)
		expanded := make([]string, 0, len(statuses))
		for _, s := range statuses {
			if s == "active" {
				expanded = append(expanded, "activated")
			} else {
				expanded = append(expanded, s)
			}
		}
		filter.Statuses = expanded
	}
	if v := q.Get("since"); v != "" {
		ms, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			http.Error(w, "invalid since: expected unix milliseconds", http.StatusBadRequest)
			return
		}
		t := time.UnixMilli(ms)
		filter.Since = &t
	}

	limit := defaultLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			http.Error(w, "invalid limit", http.StatusBadRequest)
			return
		}
		if n > maxLimit {
			n = maxLimit
		}
		limit = n
	}
	filter.Limit = &limit

	rows, err := h.repo.QueryTwaps(r.Context(), filter)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	out := make([]twapResponse, len(rows))
	for i, t := range rows {
		out[i] = rowToResponse(t)
	}
	writeJSON(w, out)
}

func (h *Handler) getTwap(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("twap_id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid twap_id", http.StatusBadRequest)
		return
	}
	row, ok, err := h.repo.FindTwap(r.Context(), id)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		return
	}
	writeJSON(w, rowToResponse(row))
}

func (h *Handler) getTwapSlices(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("twap_id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid twap_id", http.StatusBadRequest)
		return
	}
	rows, err := h.repo.LoadSliceFills(r.Context(), id)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	out := make([]sliceFillResponse, len(rows))
	for i, s := range rows {
		out[i] = sliceFillResponse{
			TwapID: s.TwapID,
			Time:   s.Time.UnixMilli(),
			Px:     s.Px,
			Sz:     s.Sz,
			Side:   s.Side,
			Dir:    s.Dir,
			Oid:    s.Oid,
			Tid:    s.Tid,
			Hash:   s.Hash,
		}
	}
	writeJSON(w, out)
}

func rowToResponse(t database.TwapRow) twapResponse {
	side := "buy"
	if t.Side == "A" {
		side = "sell"
	}
	resp := twapResponse{
		TwapID:              t.TwapID,
		Hash:                t.Hash,
		User:                t.UserAddress,
		Coin:                t.Coin,
		MarketType:          t.MarketType,
		Side:                side,
		Sz:                  t.Sz,
		Minutes:             t.Minutes,
		Randomize:           t.Randomize,
		ReduceOnly:          t.ReduceOnly,
		StartedAt:           t.StartedAt.UnixMilli(),
		ExecutedSz:          t.ExecutedSz,
		ExecutedNtl:         t.ExecutedNtl,
		TotalNtlAtDetect:    t.TotalNtlAtDetect,
		Status:              t.Status,
		Description:         t.Description,
		PublishedMilestones: t.PublishedMilestones,
		DetectedAt:          t.DetectedAt.UnixMilli(),
		LastSeenAt:          t.LastSeenAt.UnixMilli(),
	}
	if resp.PublishedMilestones == nil {
		resp.PublishedMilestones = []int{}
	}
	if t.FinalizedAt != nil {
		ms := t.FinalizedAt.UnixMilli()
		resp.FinalizedAt = &ms
	}
	return resp
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
