package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"warden/services/impulse/internal/database"
)

type klineImpulseResponse struct {
	ID         int64   `json:"id"`
	BaseAsset  string  `json:"base_asset"`
	Symbol     string  `json:"symbol"`
	Exchange   string  `json:"exchange"`
	MarketType string  `json:"market_type"`
	Interval   string  `json:"interval"`
	Direction  string  `json:"direction"`
	Percent    float64 `json:"percent"`
	Timestamp  int64   `json:"timestamp"`
}

type KlineImpulsesHandler struct {
	repo *database.KlineImpulsesRepo
}

func NewKlineImpulsesHandler(repo *database.KlineImpulsesRepo) *KlineImpulsesHandler {
	return &KlineImpulsesHandler{repo: repo}
}

func (h *KlineImpulsesHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/impulses/kline", h.getKlineImpulses)
}

func (h *KlineImpulsesHandler) getKlineImpulses(w http.ResponseWriter, r *http.Request) {
	var filter database.KlineImpulseFilter

	if v := r.URL.Query().Get("interval"); v != "" {
		filter.Interval = &v
	}
	if v := r.URL.Query().Get("exchange"); v != "" {
		filter.Exchange = &v
	}
	if v := r.URL.Query().Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			ts, err2 := strconv.ParseInt(v, 10, 64)
			if err2 != nil {
				http.Error(w, "invalid since: expected RFC3339 or unix timestamp", http.StatusBadRequest)
				return
			}
			t = time.Unix(ts, 0)
		}
		filter.Since = &t
	}

	items, err := h.repo.Query(r.Context(), filter)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	result := make([]klineImpulseResponse, len(items))
	for i, item := range items {
		result[i] = klineImpulseResponse{
			ID:         item.ID,
			BaseAsset:  item.BaseAsset,
			Symbol:     item.Symbol,
			Exchange:   item.Exchange,
			MarketType: item.MarketType,
			Interval:   item.Interval,
			Direction:  item.Direction,
			Percent:    item.Percent,
			Timestamp:  item.Timestamp.UnixMilli(),
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
