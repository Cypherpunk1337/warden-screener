package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
	"warden/services/candles/internal/config"
	"warden/services/candles/internal/database"
)

type candleResponse struct {
	Symbol             string   `json:"symbol"`
	OpenTime           int64    `json:"open_time"`
	CloseTime          int64    `json:"close_time"`
	Open               float64  `json:"open"`
	High               float64  `json:"high"`
	Low                float64  `json:"low"`
	Close              float64  `json:"close"`
	VolumeUSDT         float64  `json:"volume_usdt"`
	TradeCount         *int64   `json:"trade_count,omitempty"`
	TakerBuyVolumeUSDT *float64 `json:"taker_buy_volume_usdt,omitempty"`
}

type Handler struct {
	pool *pgxpool.Pool
}

func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{pool: pool}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/candles/{exchange}/{market_type}/{symbol}", h.getCandles)
	mux.HandleFunc("POST /api/v1/candles/{exchange}/{market_type}/batch", h.getCandlesBatch)
	mux.HandleFunc("POST /api/v1/candles/{exchange}/{market_type}/batch/columns", h.getCandlesBatchColumns)
}

type priceCandleResponse struct {
	OpenTime int64   `json:"open_time"`
	High     float64 `json:"high"`
	Low      float64 `json:"low"`
	Close    float64 `json:"close"`
}

type candlesBatchRequest struct {
	Interval string   `json:"interval"`
	Limit    int      `json:"limit"`
	Symbols  []string `json:"symbols"`
}

func isIdentifier(v string) bool {
	if v == "" {
		return false
	}
	for _, r := range v {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func (h *Handler) getCandlesBatch(w http.ResponseWriter, r *http.Request) {
	exchange := r.PathValue("exchange")
	marketType := r.PathValue("market_type")
	if !isIdentifier(exchange) || !isIdentifier(marketType) {
		http.Error(w, "invalid market", http.StatusBadRequest)
		return
	}

	var req candlesBatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	if req.Limit < 1 || req.Limit > 2000 {
		http.Error(w, "invalid limit", http.StatusBadRequest)
		return
	}
	if _, err := config.IntervalMs(req.Interval); err != nil {
		http.Error(w, "invalid interval", http.StatusBadRequest)
		return
	}

	repo := database.NewCandlesRepo(h.pool, exchange, marketType, req.Interval)
	bySymbol, err := repo.GetLastPricesBySymbols(r.Context(), req.Symbols, req.Limit)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	result := make(map[string][]priceCandleResponse, len(bySymbol))
	for symbol, candles := range bySymbol {
		converted := make([]priceCandleResponse, len(candles))
		for i, c := range candles {
			converted[i] = priceCandleResponse{OpenTime: c.OpenTime, High: c.High, Low: c.Low, Close: c.Close}
		}
		result[symbol] = converted
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func (h *Handler) getCandles(w http.ResponseWriter, r *http.Request) {
	exchange := r.PathValue("exchange")
	marketType := r.PathValue("market_type")
	symbol := r.PathValue("symbol")

	limit := 30
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 2000 {
			http.Error(w, "invalid limit", http.StatusBadRequest)
			return
		}
		limit = n
	}

	interval := r.URL.Query().Get("interval")
	if interval == "" {
		interval = "1m"
	}
	if _, err := config.IntervalMs(interval); err != nil {
		http.Error(w, "invalid interval", http.StatusBadRequest)
		return
	}

	repo := database.NewCandlesRepo(h.pool, exchange, marketType, interval)
	candles, err := repo.GetLastN(r.Context(), symbol, limit)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	result := make([]candleResponse, len(candles))
	for i, c := range candles {
		result[i] = candleResponse{
			Symbol:             c.Symbol,
			OpenTime:           c.OpenTime,
			CloseTime:          c.CloseTime,
			Open:               c.Open,
			High:               c.High,
			Low:                c.Low,
			Close:              c.Close,
			VolumeUSDT:         c.VolumeUSDT,
			TradeCount:         c.TradeCount,
			TakerBuyVolumeUSDT: c.TakerBuyVolumeUSDT,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

type candleColumnsResponse struct {
	OpenTime           []int64    `json:"open_time"`
	CloseTime          []int64    `json:"close_time"`
	Open               []float64  `json:"open"`
	High               []float64  `json:"high"`
	Low                []float64  `json:"low"`
	Close              []float64  `json:"close"`
	VolumeUSDT         []float64  `json:"volume_usdt"`
	TradeCount         []*int64   `json:"trade_count"`
	TakerBuyVolumeUSDT []*float64 `json:"taker_buy_volume_usdt"`
}

func (h *Handler) getCandlesBatchColumns(w http.ResponseWriter, r *http.Request) {
	exchange := r.PathValue("exchange")
	marketType := r.PathValue("market_type")
	if !isIdentifier(exchange) || !isIdentifier(marketType) {
		http.Error(w, "invalid market", http.StatusBadRequest)
		return
	}

	var req candlesBatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	if req.Limit < 1 || req.Limit > 2000 {
		http.Error(w, "invalid limit", http.StatusBadRequest)
		return
	}
	if _, err := config.IntervalMs(req.Interval); err != nil {
		http.Error(w, "invalid interval", http.StatusBadRequest)
		return
	}

	repo := database.NewCandlesRepo(h.pool, exchange, marketType, req.Interval)
	bySymbol, err := repo.GetLastNBySymbols(r.Context(), req.Symbols, req.Limit)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	result := make(map[string]candleColumnsResponse, len(bySymbol))
	for symbol, candles := range bySymbol {
		n := len(candles)
		cols := candleColumnsResponse{
			OpenTime:           make([]int64, n),
			CloseTime:          make([]int64, n),
			Open:               make([]float64, n),
			High:               make([]float64, n),
			Low:                make([]float64, n),
			Close:              make([]float64, n),
			VolumeUSDT:         make([]float64, n),
			TradeCount:         make([]*int64, n),
			TakerBuyVolumeUSDT: make([]*float64, n),
		}
		for i, c := range candles {
			cols.OpenTime[i], cols.CloseTime[i] = c.OpenTime, c.CloseTime
			cols.Open[i], cols.High[i], cols.Low[i], cols.Close[i] = c.Open, c.High, c.Low, c.Close
			cols.VolumeUSDT[i], cols.TradeCount[i], cols.TakerBuyVolumeUSDT[i] = c.VolumeUSDT, c.TradeCount, c.TakerBuyVolumeUSDT
		}
		result[symbol] = cols
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
