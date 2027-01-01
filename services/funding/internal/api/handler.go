package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"warden/services/funding/internal/store"
)

type fundingResponse struct {
	Symbol          string  `json:"symbol"`
	BaseAsset       string  `json:"base_asset"`
	Exchange        string  `json:"exchange"`
	MarketType      string  `json:"market_type"`
	Rate            float64 `json:"rate"`
	NextFundingTime int64   `json:"next_funding_time"`
	UpdatedAt       int64   `json:"updated_at"`
}

type Handler struct {
	exchange   string
	marketType string
	store      *store.Store
}

func NewHandler(exchange, marketType string, st *store.Store) *Handler {
	return &Handler{
		exchange:   exchange,
		marketType: marketType,
		store:      st,
	}
}

func (h *Handler) Register(mux *http.ServeMux) {
	prefix := fmt.Sprintf("/api/v1/funding/%s/%s", h.exchange, h.marketType)
	mux.HandleFunc("GET "+prefix+"/snapshot", h.getSnapshot)
	mux.HandleFunc("GET "+prefix, h.getOne)
}

func (h *Handler) getSnapshot(w http.ResponseWriter, r *http.Request) {
	items := h.store.Snapshot()
	out := make([]fundingResponse, 0, len(items))
	for _, it := range items {
		if it.NextFundingTime == 0 {
			continue
		}
		out = append(out, fundingResponse{
			Symbol:          it.Symbol,
			BaseAsset:       it.BaseAsset,
			Exchange:        h.exchange,
			MarketType:      h.marketType,
			Rate:            it.Rate,
			NextFundingTime: it.NextFundingTime,
			UpdatedAt:       it.UpdatedAt.UnixMilli(),
		})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

func (h *Handler) getOne(w http.ResponseWriter, r *http.Request) {
	symbol := r.URL.Query().Get("symbol")
	if symbol == "" {
		http.Error(w, "symbol is required", http.StatusBadRequest)
		return
	}
	item, ok := h.store.Get(symbol)
	if !ok || item.NextFundingTime == 0 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(fundingResponse{
		Symbol:          item.Symbol,
		BaseAsset:       item.BaseAsset,
		Exchange:        h.exchange,
		MarketType:      h.marketType,
		Rate:            item.Rate,
		NextFundingTime: item.NextFundingTime,
		UpdatedAt:       item.UpdatedAt.UnixMilli(),
	})
}
