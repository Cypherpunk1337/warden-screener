package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"warden/services/metrics/internal/database"
)

type metricsResponse struct {
	Symbol        string   `json:"symbol"`
	Exchange      string   `json:"exchange"`
	MarketType    string   `json:"market_type"`
	Volume24hUSDT *float64 `json:"volume24h_usdt"`
	Change24hPct  *float64 `json:"change24h_pct"`
	TradeCount24h *int64   `json:"trade_count_24h"`
	NATR          *float64 `json:"natr"`
	NATR1m30      *float64 `json:"natr_1m_30"`
	NATR5m14      *float64 `json:"natr_5m_14"`
	Correlation   *float64 `json:"correlation"`
	Range5m       *float64 `json:"range_5m"`
}

type Handler struct {
	repo *database.MetricsRepo
}

func NewHandler(repo *database.MetricsRepo) *Handler {
	return &Handler{repo: repo}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/metrics/{exchange}/{market_type}", h.getMetrics)
}

func parseSymbolsParam(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func (h *Handler) getMetrics(w http.ResponseWriter, r *http.Request) {
	exchange := r.PathValue("exchange")
	marketType := r.PathValue("market_type")

	var metrics []database.Metrics
	var err error
	if requested := parseSymbolsParam(r.URL.Query().Get("symbols")); len(requested) > 0 {
		metrics, err = h.repo.GetBySymbols(r.Context(), exchange, marketType, requested)
	} else {
		metrics, err = h.repo.GetAll(r.Context(), exchange, marketType)
	}
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	result := make([]metricsResponse, len(metrics))
	for i, m := range metrics {
		result[i] = metricsResponse{
			Symbol:        m.Symbol,
			Exchange:      m.Exchange,
			MarketType:    m.MarketType,
			Volume24hUSDT: m.Volume24hUSDT,
			Change24hPct:  m.Change24hPct,
			TradeCount24h: m.TradeCount24h,
			NATR:          m.NATR,
			NATR1m30:      m.NATR1m30,
			NATR5m14:      m.NATR5m14,
			Correlation:   m.Correlation,
			Range5m:       m.Range5m,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
