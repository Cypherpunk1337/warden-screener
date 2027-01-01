package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"warden/internal/localuser"

	"github.com/google/uuid"

	"warden/services/alerts/internal/database"
)

type trendAlertDTO struct {
	ID                 uuid.UUID  `json:"id"`
	Exchange           string     `json:"exchange"`
	Market             string     `json:"market"`
	Symbol             string     `json:"symbol"`
	T1                 int64      `json:"t1"`
	P1                 float64    `json:"p1"`
	T2                 int64      `json:"t2"`
	P2                 float64    `json:"p2"`
	Direction          string     `json:"direction"`
	Status             string     `json:"status"`
	TriggeredAt        *time.Time `json:"triggered_at,omitempty"`
	TriggeredPrice     *float64   `json:"triggered_price,omitempty"`
	TriggeredLineValue *float64   `json:"triggered_line_value,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
}

type trendListResponse struct {
	Items       []trendAlertDTO `json:"items"`
	NextCursor  *time.Time      `json:"next_cursor,omitempty"`
	ActiveCount int             `json:"active_count"`
}

func toTrendDTO(a database.TrendAlert) trendAlertDTO {
	return trendAlertDTO{
		ID:                 a.ID,
		Exchange:           a.Exchange,
		Market:             a.Market,
		Symbol:             a.Symbol,
		T1:                 a.T1,
		P1:                 a.P1,
		T2:                 a.T2,
		P2:                 a.P2,
		Direction:          a.Direction,
		Status:             a.Status,
		TriggeredAt:        a.TriggeredAt,
		TriggeredPrice:     a.TriggeredPrice,
		TriggeredLineValue: a.TriggeredLineValue,
		CreatedAt:          a.CreatedAt,
	}
}

func isValidTrendDirection(d string) bool {
	return d == database.TrendDirectionCrossUp ||
		d == database.TrendDirectionCrossDown
}

func normalizeTrendPoints(t1 int64, p1 float64, t2 int64, p2 float64) (int64, float64, int64, float64) {
	if t1 > t2 {
		return t2, p2, t1, p1
	}
	return t1, p1, t2, p2
}

func (h *Handler) createTrendAlert(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	var req createTrendAlertRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	exchange := strings.ToLower(strings.TrimSpace(req.Exchange))
	market := strings.ToLower(strings.TrimSpace(req.Market))
	symbol := strings.ToUpper(strings.TrimSpace(req.Symbol))

	if !isSupportedMarket(exchange, market) {
		writeError(w, http.StatusBadRequest, "unsupported exchange or market")
		return
	}
	if symbol == "" {
		writeError(w, http.StatusBadRequest, "symbol is required")
		return
	}
	if req.P1 <= 0 || req.P2 <= 0 {
		writeError(w, http.StatusBadRequest, "prices must be positive")
		return
	}
	if req.T1 == req.T2 {
		writeError(w, http.StatusBadRequest, "t1 must differ from t2")
		return
	}
	if !isValidTrendDirection(req.Direction) {
		writeError(w, http.StatusBadRequest, "invalid direction")
		return
	}

	t1, p1, t2, p2 := normalizeTrendPoints(req.T1, req.P1, req.T2, req.P2)

	created, err := h.trendAlerts.Insert(r.Context(), database.TrendAlert{
		UserID:    userID,
		Exchange:  exchange,
		Market:    market,
		Symbol:    symbol,
		T1:        t1,
		P1:        p1,
		T2:        t2,
		P2:        p2,
		Direction: req.Direction,
	})
	if err != nil {
		slog.Error("insert trend alert", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	if err := publishTrendCreated(h.nc, created); err != nil {
		slog.Error("publish trend created", "alert_id", created.ID, "error", err)
	}

	writeJSON(w, http.StatusCreated, toTrendDTO(created))
}

func (h *Handler) listTrendAlerts(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	q := r.URL.Query()

	status := q.Get("status")
	if status != "" && status != database.StatusActive && status != database.StatusTriggered {
		writeError(w, http.StatusBadRequest, "invalid status")
		return
	}

	limitStr := q.Get("limit")
	if limitStr == "" {
		writeError(w, http.StatusBadRequest, "limit is required")
		return
	}
	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 || limit > h.listLimitMax {
		writeError(w, http.StatusBadRequest, "invalid limit")
		return
	}

	var cursor *time.Time
	if c := q.Get("cursor"); c != "" {
		t, err := time.Parse(time.RFC3339Nano, c)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid cursor")
			return
		}
		cursor = &t
	}

	items, err := h.trendAlerts.ListByUser(r.Context(), database.ListFilter{
		UserID: userID,
		Status: status,
		Limit:  limit,
		Cursor: cursor,
	})
	if err != nil {
		slog.Error("list trend alerts", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	out := make([]trendAlertDTO, len(items))
	for i, a := range items {
		out[i] = toTrendDTO(a)
	}

	var next *time.Time
	if len(items) == limit {
		t := items[len(items)-1].CreatedAt
		next = &t
	}

	activeCount, err := h.alerts.CountActiveTotal(r.Context(), userID)
	if err != nil {
		slog.Error("count alerts", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	writeJSON(w, http.StatusOK, trendListResponse{
		Items:       out,
		NextCursor:  next,
		ActiveCount: activeCount,
	})
}

func (h *Handler) updateTrendAlert(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req updateTrendAlertRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.P1 <= 0 || req.P2 <= 0 {
		writeError(w, http.StatusBadRequest, "prices must be positive")
		return
	}
	if req.T1 == req.T2 {
		writeError(w, http.StatusBadRequest, "t1 must differ from t2")
		return
	}
	if !isValidTrendDirection(req.Direction) {
		writeError(w, http.StatusBadRequest, "invalid direction")
		return
	}

	t1, p1, t2, p2 := normalizeTrendPoints(req.T1, req.P1, req.T2, req.P2)

	updated, err := h.trendAlerts.Update(r.Context(), id, userID, t1, p1, t2, p2, req.Direction)
	if err != nil {
		if errors.Is(err, database.ErrTrendAlertNotFound) {
			writeError(w, http.StatusNotFound, "trend alert not found")
			return
		}
		slog.Error("update trend alert", "alert_id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	if err := publishTrendUpdated(h.nc, updated); err != nil {
		slog.Error("publish trend updated", "alert_id", updated.ID, "error", err)
	}

	writeJSON(w, http.StatusOK, toTrendDTO(updated))
}

func (h *Handler) clearTrendAlerts(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	deleted, err := h.trendAlerts.DeleteAllActive(r.Context(), userID)
	if err != nil {
		slog.Error("clear trend alerts", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	for _, a := range deleted {
		if err := publishTrendDeleted(h.nc, a); err != nil {
			slog.Error("publish trend deleted", "alert_id", a.ID, "error", err)
		}
	}

	writeJSON(w, http.StatusOK, clearResponse{Deleted: len(deleted)})
}

func (h *Handler) deleteTrendAlert(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	deleted, err := h.trendAlerts.Delete(r.Context(), id, userID)
	if err != nil {
		if errors.Is(err, database.ErrTrendAlertNotFound) {
			writeError(w, http.StatusNotFound, "trend alert not found")
			return
		}
		slog.Error("delete trend alert", "alert_id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	if deleted.Status == database.StatusActive {
		if err := publishTrendDeleted(h.nc, deleted); err != nil {
			slog.Error("publish trend deleted", "alert_id", deleted.ID, "error", err)
		}
	}

	writeJSON(w, http.StatusNoContent, nil)
}
