package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"warden/services/candles/internal/binance"
)

type BinanceHandler struct {
	svc *binance.Service
}

func NewBinanceHandler(svc *binance.Service) *BinanceHandler {
	return &BinanceHandler{svc: svc}
}

func (h *BinanceHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/binance/futures/agg-trades", h.getAggTrades)
}

func (h *BinanceHandler) getAggTrades(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	symbol := q.Get("symbol")
	if symbol == "" {
		http.Error(w, "symbol required", http.StatusBadRequest)
		return
	}

	fromMs, err := strconv.ParseInt(q.Get("from_ms"), 10, 64)
	if err != nil || fromMs <= 0 {
		http.Error(w, "from_ms invalid", http.StatusBadRequest)
		return
	}
	toMs, err := strconv.ParseInt(q.Get("to_ms"), 10, 64)
	if err != nil || toMs <= 0 {
		http.Error(w, "to_ms invalid", http.StatusBadRequest)
		return
	}

	params := binance.WindowParams{
		Symbol: symbol,
		FromMs: fromMs,
		ToMs:   toMs,
	}
	if raw := q.Get("boundary_agg_id"); raw != "" {
		boundary, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			http.Error(w, "boundary_agg_id invalid", http.StatusBadRequest)
			return
		}
		params.BoundaryAggID = boundary
		params.HasBoundary = true
	}

	trades, err := h.svc.FetchWindow(r.Context(), params)
	if err != nil {
		switch {
		case errors.Is(err, binance.ErrInvalidRange):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, binance.ErrWindowTooLarge):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, binance.ErrSymbolRequired):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, binance.ErrRateLimited):
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		default:
			slog.Error("binance agg-trades upstream error", "symbol", symbol, "from_ms", fromMs, "to_ms", toMs, "error", err)
			http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(trades)
}
