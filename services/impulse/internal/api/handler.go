package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"warden/services/impulse/internal/database"
)

type impulseResponse struct {
	ID              int64   `json:"id"`
	BaseAsset       string  `json:"base_asset"`
	Symbol          string  `json:"symbol"`
	Exchange        string  `json:"exchange"`
	MarketType      string  `json:"market_type"`
	Direction       string  `json:"direction"`
	BasePrice       float64 `json:"base_price"`
	Price           float64 `json:"price"`
	Distance        float64 `json:"distance"`
	Timestamp       int64   `json:"timestamp"`
	TotalBuyVolume  float64 `json:"total_buy_volume"`
	TotalSellVolume float64 `json:"total_sell_volume"`
	NetVolume       float64 `json:"net_volume"`
	TradesCount     int     `json:"trades_count"`
}

type Handler struct {
	repo *database.ImpulsesRepo
}

func NewHandler(repo *database.ImpulsesRepo) *Handler {
	return &Handler{repo: repo}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/impulses", h.getImpulses)
}

func (h *Handler) getImpulses(w http.ResponseWriter, r *http.Request) {
	var filter database.ImpulseFilter

	if v := r.URL.Query().Get("net_volume"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			http.Error(w, "invalid net_volume", http.StatusBadRequest)
			return
		}
		filter.NetVolume = &f
	}

	if v := r.URL.Query().Get("direction"); v != "" {
		filter.Direction = &v
	}

	if v := r.URL.Query().Get("symbol"); v != "" {
		filter.Symbol = &v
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

	impulses, err := h.repo.Query(r.Context(), filter)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	result := make([]impulseResponse, len(impulses))
	for i, imp := range impulses {
		result[i] = impulseResponse{
			ID:              imp.ID,
			BaseAsset:       imp.BaseAsset,
			Symbol:          imp.Symbol,
			Exchange:        imp.Exchange,
			MarketType:      imp.MarketType,
			Direction:       imp.Direction,
			BasePrice:       imp.BasePrice,
			Price:           imp.Price,
			Distance:        imp.Distance,
			Timestamp:       imp.Timestamp.UnixMilli(),
			TotalBuyVolume:  imp.TotalBuyVolume,
			TotalSellVolume: imp.TotalSellVolume,
			NetVolume:       imp.NetVolume,
			TradesCount:     imp.TradesCount,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
