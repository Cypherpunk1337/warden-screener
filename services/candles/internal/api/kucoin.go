package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"warden/services/candles/internal/kucoin"
)

type KucoinHandler struct {
	svc *kucoin.Service
}

func NewKucoinHandler(svc *kucoin.Service) *KucoinHandler {
	return &KucoinHandler{svc: svc}
}

func (h *KucoinHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/kucoin/{market_type}/klines", h.getKlines)
	mux.HandleFunc("GET /api/v1/kucoin/{market_type}/time", h.getServerTime)
}

func (h *KucoinHandler) getServerTime(w http.ResponseWriter, r *http.Request) {
	body, err := h.svc.FetchServerTime(r.Context(), r.PathValue("market_type"))
	if err != nil {
		if errors.Is(err, kucoin.ErrInvalidMarket) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		slog.Error("kucoin server time upstream error", "market_type", r.PathValue("market_type"), "error", err)
		http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

func (h *KucoinHandler) getKlines(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, err := strconv.ParseInt(q.Get("from"), 10, 64)
	if err != nil {
		http.Error(w, "from invalid", http.StatusBadRequest)
		return
	}
	to, err := strconv.ParseInt(q.Get("to"), 10, 64)
	if err != nil {
		http.Error(w, "to invalid", http.StatusBadRequest)
		return
	}

	body, err := h.svc.FetchKlines(r.Context(), kucoin.KlinesParams{
		MarketType: r.PathValue("market_type"),
		Symbol:     q.Get("symbol"),
		Interval:   q.Get("interval"),
		FromSec:    from,
		ToSec:      to,
	})
	if err != nil {
		switch {
		case errors.Is(err, kucoin.ErrSymbolRequired),
			errors.Is(err, kucoin.ErrInvalidInterval),
			errors.Is(err, kucoin.ErrInvalidMarket),
			errors.Is(err, kucoin.ErrInvalidRange):
			http.Error(w, err.Error(), http.StatusBadRequest)
		default:
			slog.Error("kucoin klines upstream error", "market_type", r.PathValue("market_type"), "symbol", q.Get("symbol"), "interval", q.Get("interval"), "error", err)
			http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}
