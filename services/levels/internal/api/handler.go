package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"warden/services/levels/internal/config"
	"warden/services/levels/internal/database"
)

type touchResponse struct {
	CandleOpenTime   string  `json:"candle_open_time"`
	EventType        string  `json:"event_type"`
	DeviationPercent float64 `json:"deviation_percent"`
}

type levelResponse struct {
	ID                int64           `json:"id"`
	Exchange          string          `json:"exchange"`
	MarketType        string          `json:"market_type"`
	Symbol            string          `json:"symbol"`
	Side              string          `json:"side"`
	Timeframe         string          `json:"timeframe"`
	TolerancePct      float64         `json:"tolerance_pct"`
	Price             float64         `json:"price"`
	LevelTimestamp    string          `json:"level_timestamp"`
	Breakout          bool            `json:"breakout"`
	BreakoutTimestamp *string         `json:"breakout_timestamp"`
	TouchCount        int             `json:"touch_count"`
	Touches           []touchResponse `json:"touches"`
}

type Handler struct {
	repo           *database.LevelsRepo
	tolerancesByTF map[string]float64
}

func NewHandler(repo *database.LevelsRepo, timeframes []config.Timeframe) *Handler {
	tolerances := make(map[string]float64, len(timeframes))
	for _, tf := range timeframes {
		tolerances[tf.Interval] = tf.TolerancePct
	}
	return &Handler{repo: repo, tolerancesByTF: tolerances}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/levels/{exchange}/{market_type}", h.getLevels)
	mux.HandleFunc("GET /api/v1/levels/{exchange}/{market_type}/summary", h.getLevelsSummary)
	mux.HandleFunc("GET /api/v1/trend-lines/{exchange}/{market_type}", h.getTrendLines)
}

func (h *Handler) getLevels(w http.ResponseWriter, r *http.Request) {
	exchange := r.PathValue("exchange")
	marketType := r.PathValue("market_type")

	symbol := r.URL.Query().Get("symbol")
	if symbol == "" {
		http.Error(w, "symbol is required", http.StatusBadRequest)
		return
	}

	timeframe := r.URL.Query().Get("timeframe")
	if timeframe == "" {
		timeframe = "1m"
	}

	levels, err := h.repo.LoadLevels(r.Context(), exchange, marketType, symbol, timeframe)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	result := make([]levelResponse, len(levels))
	for i, l := range levels {
		var breakoutTS *string
		if l.BreakoutTimestamp != nil {
			s := l.BreakoutTimestamp.UTC().Format("2006-01-02T15:04:05Z")
			breakoutTS = &s
		}

		touches := make([]touchResponse, len(l.Touches))
		for j, t := range l.Touches {
			touches[j] = touchResponse{
				CandleOpenTime: t.UTC().Format("2006-01-02T15:04:05Z"),
				EventType:      "touch",
			}
		}

		result[i] = levelResponse{
			ID:                l.ID,
			Exchange:          l.Exchange,
			MarketType:        l.MarketType,
			Symbol:            l.Symbol,
			Side:              l.Side,
			Timeframe:         l.Timeframe,
			TolerancePct:      h.tolerancesByTF[l.Timeframe],
			Price:             l.Price,
			LevelTimestamp:    l.LevelTimestamp.UTC().Format("2006-01-02T15:04:05Z"),
			Breakout:          l.Breakout,
			BreakoutTimestamp: breakoutTS,
			TouchCount:        l.TouchCount,
			Touches:           touches,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

type levelSummaryResponse struct {
	Symbol          string  `json:"symbol"`
	Side            string  `json:"side"`
	Price           float64 `json:"price"`
	TouchCount      int     `json:"touch_count"`
	DistancePercent float64 `json:"distance_percent"`
}

func (h *Handler) getLevelsSummary(w http.ResponseWriter, r *http.Request) {
	exchange := r.PathValue("exchange")
	marketType := r.PathValue("market_type")

	timeframe := r.URL.Query().Get("timeframe")
	if timeframe == "" {
		timeframe = "1m"
	}

	minTouches := 1
	if raw := r.URL.Query().Get("min_touches"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			http.Error(w, "invalid min_touches", http.StatusBadRequest)
			return
		}
		minTouches = parsed
	}

	summaries, err := h.repo.LoadLevelSummaries(r.Context(), exchange, marketType, timeframe, minTouches)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	result := make([]levelSummaryResponse, len(summaries))
	for i, s := range summaries {
		result[i] = levelSummaryResponse{
			Symbol:          s.Symbol,
			Side:            s.Side,
			Price:           s.Price,
			TouchCount:      s.TouchCount,
			DistancePercent: s.DistancePercent,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

type trendPointResponse struct {
	Time  string  `json:"time"`
	Price float64 `json:"price"`
}

type trendLineResponse struct {
	ID         int64                `json:"id"`
	Exchange   string               `json:"exchange"`
	MarketType string               `json:"market_type"`
	Symbol     string               `json:"symbol"`
	Timeframe  string               `json:"timeframe"`
	Side       string               `json:"side"`
	Slope      float64              `json:"slope"`
	Start      trendPointResponse   `json:"start"`
	End        trendPointResponse   `json:"end"`
	TouchCount int                  `json:"touch_count"`
	Touches    []trendPointResponse `json:"touches"`
}

func (h *Handler) getTrendLines(w http.ResponseWriter, r *http.Request) {
	exchange := r.PathValue("exchange")
	marketType := r.PathValue("market_type")

	symbol := r.URL.Query().Get("symbol")
	if symbol == "" {
		http.Error(w, "symbol is required", http.StatusBadRequest)
		return
	}

	timeframe := r.URL.Query().Get("timeframe")
	if timeframe == "" {
		timeframe = "1m"
	}

	lines, err := h.repo.LoadTrendLines(r.Context(), exchange, marketType, symbol, timeframe)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	result := make([]trendLineResponse, len(lines))
	for i, l := range lines {
		touches := make([]trendPointResponse, 0, len(l.Touches))
		for j := range l.Touches {
			price := 0.0
			if j < len(l.TouchPrices) {
				price = l.TouchPrices[j]
			}
			touches = append(touches, trendPointResponse{
				Time:  l.Touches[j].UTC().Format("2006-01-02T15:04:05Z"),
				Price: price,
			})
		}
		result[i] = trendLineResponse{
			ID:         l.ID,
			Exchange:   l.Exchange,
			MarketType: l.MarketType,
			Symbol:     l.Symbol,
			Timeframe:  l.Timeframe,
			Side:       l.Side,
			Slope:      l.Slope,
			Start: trendPointResponse{
				Time:  l.StartTime.UTC().Format("2006-01-02T15:04:05Z"),
				Price: l.StartPrice,
			},
			End: trendPointResponse{
				Time:  l.EndTime.UTC().Format("2006-01-02T15:04:05Z"),
				Price: l.EndPrice,
			},
			TouchCount: l.TouchCount,
			Touches:    touches,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
