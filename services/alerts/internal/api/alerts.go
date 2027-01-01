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
	"warden/services/alerts/internal/worker"
)

type alertDTO struct {
	ID             uuid.UUID  `json:"id"`
	Exchange       string     `json:"exchange"`
	Market         string     `json:"market"`
	Symbol         string     `json:"symbol"`
	Price          float64    `json:"price"`
	Status         string     `json:"status"`
	TriggeredAt    *time.Time `json:"triggered_at,omitempty"`
	TriggeredPrice *float64   `json:"triggered_price,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

type listResponse struct {
	Items       []alertDTO `json:"items"`
	NextCursor  *time.Time `json:"next_cursor,omitempty"`
	ActiveCount int        `json:"active_count"`
}

type clearResponse struct {
	Deleted int `json:"deleted"`
}

func toDTO(a database.Alert) alertDTO {
	return alertDTO{
		ID:             a.ID,
		Exchange:       a.Exchange,
		Market:         a.Market,
		Symbol:         a.Symbol,
		Price:          a.Price,
		Status:         a.Status,
		TriggeredAt:    a.TriggeredAt,
		TriggeredPrice: a.TriggeredPrice,
		CreatedAt:      a.CreatedAt,
	}
}

func isSupportedMarket(exchange, market string) bool {
	return (exchange == worker.ExchangeBinance && market == worker.MarketFutures) ||
		(exchange == worker.ExchangeBybit && market == worker.MarketLinear) ||
		(exchange == worker.ExchangeOkx && market == worker.MarketSwap) ||
		(exchange == "binance" && market == "spot") ||
		(exchange == "bybit" && market == "spot") ||
		(exchange == "okx" && market == "spot") ||
		(exchange == "gate" && market == "futures") ||
		(exchange == "gate" && market == "spot") ||
		(exchange == "aster" && market == "futures") ||
		(exchange == "aster" && market == "spot") ||
		(exchange == "bitget" && market == "futures") ||
		(exchange == "bitget" && market == "spot") ||
		(exchange == "kucoin" && market == "futures") ||
		(exchange == "kucoin" && market == "spot") ||
		(exchange == "hyperliquid" && market == "futures")
}

func (h *Handler) createAlert(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	var req createAlertRequest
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
	if req.Price <= 0 {
		writeError(w, http.StatusBadRequest, "price must be positive")
		return
	}

	created, err := h.alerts.Insert(r.Context(), database.Alert{
		UserID:   userID,
		Exchange: exchange,
		Market:   market,
		Symbol:   symbol,
		Price:    req.Price,
	})
	if err != nil {
		slog.Error("insert alert", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	if err := publishAlertCreated(h.nc, created); err != nil {
		slog.Error("publish alert.created", "alert_id", created.ID, "error", err)
	}

	writeJSON(w, http.StatusCreated, toDTO(created))
}

func (h *Handler) listAlerts(w http.ResponseWriter, r *http.Request) {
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

	items, err := h.alerts.ListByUser(r.Context(), database.ListFilter{
		UserID: userID,
		Status: status,
		Limit:  limit,
		Cursor: cursor,
	})
	if err != nil {
		slog.Error("list alerts", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	out := make([]alertDTO, len(items))
	for i, a := range items {
		out[i] = toDTO(a)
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

	writeJSON(w, http.StatusOK, listResponse{
		Items:       out,
		NextCursor:  next,
		ActiveCount: activeCount,
	})
}

func (h *Handler) updateAlert(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req updateAlertRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Price <= 0 {
		writeError(w, http.StatusBadRequest, "price must be positive")
		return
	}

	updated, err := h.alerts.Update(r.Context(), id, userID, req.Price)
	if err != nil {
		if errors.Is(err, database.ErrAlertNotFound) {
			writeError(w, http.StatusNotFound, "alert not found")
			return
		}
		slog.Error("update alert", "alert_id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	if err := publishAlertUpdated(h.nc, updated); err != nil {
		slog.Error("publish alert.updated", "alert_id", updated.ID, "error", err)
	}

	writeJSON(w, http.StatusOK, toDTO(updated))
}

func (h *Handler) deleteAlert(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	deleted, err := h.alerts.Delete(r.Context(), id, userID)
	if err != nil {
		if errors.Is(err, database.ErrAlertNotFound) {
			writeError(w, http.StatusNotFound, "alert not found")
			return
		}
		slog.Error("delete alert", "alert_id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	if deleted.Status == database.StatusActive {
		if err := publishAlertDeleted(h.nc, deleted); err != nil {
			slog.Error("publish alert.deleted", "alert_id", deleted.ID, "error", err)
		}
	}

	writeJSON(w, http.StatusNoContent, nil)
}

func (h *Handler) clearAlerts(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	deleted, err := h.alerts.DeleteAllActive(r.Context(), userID)
	if err != nil {
		slog.Error("clear alerts", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	for _, a := range deleted {
		if err := publishAlertDeleted(h.nc, a); err != nil {
			slog.Error("publish alert.deleted", "alert_id", a.ID, "error", err)
		}
	}

	writeJSON(w, http.StatusOK, clearResponse{Deleted: len(deleted)})
}
