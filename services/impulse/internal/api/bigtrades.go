package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"warden/services/impulse/internal/database"
)

type bigTradeResponse struct {
	BaseAsset  string  `json:"base_asset"`
	Symbol     string  `json:"symbol"`
	Exchange   string  `json:"exchange"`
	MarketType string  `json:"market_type"`
	Side       string  `json:"side"`
	Notional   float64 `json:"notional"`
	Qty        float64 `json:"qty"`
	FirstPrice float64 `json:"first_price"`
	LastPrice  float64 `json:"last_price"`
	MovePct    float64 `json:"move_pct"`
	Levels     int     `json:"levels"`
	Trades     int     `json:"trades"`
	Timestamp  int64   `json:"timestamp"`
}

type BigTradesHandler struct {
	repo          *database.BigTradesRepo
	ignoredAssets []string
}

func NewBigTradesHandler(repo *database.BigTradesRepo, ignoredAssets string) *BigTradesHandler {
	parsed := make([]string, 0)
	for _, asset := range strings.Split(ignoredAssets, ",") {
		trimmed := strings.ToUpper(strings.TrimSpace(asset))
		if trimmed != "" {
			parsed = append(parsed, trimmed)
		}
	}
	return &BigTradesHandler{repo: repo, ignoredAssets: parsed}
}

func (h *BigTradesHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/bigtrades", h.getBigTrades)
	mux.HandleFunc("GET /api/v1/bigtrades/ignored", h.getIgnoredAssets)
}

func (h *BigTradesHandler) getIgnoredAssets(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(h.ignoredAssets); err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
	}
}

func (h *BigTradesHandler) getBigTrades(w http.ResponseWriter, r *http.Request) {
	var filter database.BigTradeFilter
	q := r.URL.Query()

	if v := q.Get("symbol"); v != "" {
		filter.Symbol = &v
	}
	if v := q.Get("exchange"); v != "" {
		filter.Exchange = &v
	}
	if v := q.Get("market_type"); v != "" {
		filter.MarketType = &v
	}
	if v := q.Get("min_notional"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			http.Error(w, "invalid min_notional", http.StatusBadRequest)
			return
		}
		filter.MinNotiona = &f
	}
	if v := q.Get("min_move_pct"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < 0 {
			http.Error(w, "invalid min_move_pct", http.StatusBadRequest)
			return
		}
		filter.MinMovePct = &f
	}
	if v := q.Get("since"); v != "" {
		ts, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			http.Error(w, "invalid since: expected unix timestamp", http.StatusBadRequest)
			return
		}
		t := time.Unix(ts, 0)
		filter.Since = &t
	}
	if v := q.Get("limit"); v != "" {
		limit, err := strconv.Atoi(v)
		if err != nil || limit <= 0 {
			http.Error(w, "invalid limit", http.StatusBadRequest)
			return
		}
		filter.Limit = &limit
	}

	trades, err := h.repo.Query(r.Context(), filter)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	response := make([]bigTradeResponse, 0, len(trades))
	for _, bt := range trades {
		response = append(response, bigTradeResponse{
			BaseAsset:  bt.BaseAsset,
			Symbol:     bt.Symbol,
			Exchange:   bt.Exchange,
			MarketType: bt.MarketType,
			Side:       bt.Side,
			Notional:   bt.Notional,
			Qty:        bt.Qty,
			FirstPrice: bt.FirstPrice,
			LastPrice:  bt.LastPrice,
			MovePct:    bt.MovePct,
			Levels:     bt.Levels,
			Trades:     bt.Trades,
			Timestamp:  bt.Timestamp.UnixMilli(),
		})
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
	}
}
