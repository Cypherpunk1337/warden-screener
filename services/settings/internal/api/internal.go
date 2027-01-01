package api

import (
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
)

type sectionsItem struct {
	UserID    string         `json:"user_id"`
	Rev       int64          `json:"rev"`
	UpdatedAt time.Time      `json:"updated_at"`
	Data      map[string]any `json:"data"`
}

type historyItem struct {
	ID               int64     `json:"id"`
	Schema           int       `json:"schema"`
	Rev              int64     `json:"rev"`
	VersionUpdatedAt time.Time `json:"version_updated_at"`
	Reason           string    `json:"reason"`
	CreatedAt        time.Time `json:"created_at"`
}

func (h *Handler) listSections(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	names := q["section"]
	if len(names) == 0 {
		writeError(w, http.StatusBadRequest, "section is required")
		return
	}
	after := uuid.Nil
	if raw := q.Get("after"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid after")
			return
		}
		after = parsed
	}
	limit := h.opts.InternalPageLimit
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = min(n, h.opts.InternalPageLimit)
	}

	rows, err := h.settings.ListSections(r.Context(), names, after, limit)
	if err != nil {
		slog.Error("list sections", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	items := make([]sectionsItem, len(rows))
	for i, row := range rows {
		items[i] = sectionsItem{UserID: row.UserID.String(), Rev: row.Rev, UpdatedAt: row.UpdatedAt, Data: row.Data}
	}
	next := ""
	if len(rows) == limit {
		next = rows[len(rows)-1].UserID.String()
	}
	writeJSON(w, http.StatusOK, struct {
		Items []sectionsItem `json:"items"`
		Next  string         `json:"next"`
	}{Items: items, Next: next})
}

func pathUserID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) userSettings(w http.ResponseWriter, r *http.Request) {
	userID, ok := pathUserID(w, r)
	if !ok {
		return
	}
	names := r.URL.Query()["section"]
	if len(names) == 0 {
		doc, found, err := h.settings.Latest(r.Context(), userID, math.MaxInt32)
		if err != nil {
			slog.Error("internal get settings", "user_id", userID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if !found {
			writeJSON(w, http.StatusOK, docResponse{Data: map[string]any{}})
			return
		}
		writeJSON(w, http.StatusOK, docResponse{Schema: doc.Schema, Rev: doc.Rev, Data: doc.Data, UpdatedAt: &doc.UpdatedAt})
		return
	}
	row, found, err := h.settings.UserSections(r.Context(), userID, names)
	if err != nil {
		slog.Error("internal get sections", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if !found {
		writeJSON(w, http.StatusOK, sectionsItem{UserID: userID.String(), Data: map[string]any{}})
		return
	}
	writeJSON(w, http.StatusOK, sectionsItem{UserID: userID.String(), Rev: row.Rev, UpdatedAt: row.UpdatedAt, Data: row.Data})
}

func (h *Handler) userHistory(w http.ResponseWriter, r *http.Request) {
	userID, ok := pathUserID(w, r)
	if !ok {
		return
	}
	entries, err := h.settings.History(r.Context(), userID)
	if err != nil {
		slog.Error("internal settings history", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	items := make([]historyItem, len(entries))
	for i, e := range entries {
		items[i] = historyItem{ID: e.ID, Schema: e.Schema, Rev: e.Rev, VersionUpdatedAt: e.VersionUpdatedAt, Reason: e.Reason, CreatedAt: e.CreatedAt}
	}
	writeJSON(w, http.StatusOK, struct {
		Items []historyItem `json:"items"`
	}{Items: items})
}

func (h *Handler) restoreUser(w http.ResponseWriter, r *http.Request) {
	userID, ok := pathUserID(w, r)
	if !ok {
		return
	}
	var req struct {
		HistoryID int64 `json:"history_id"`
	}
	if err := decodeJSON(r, &req); err != nil || req.HistoryID < 1 {
		writeError(w, http.StatusBadRequest, "history_id is required")
		return
	}
	doc, changed, found, err := h.settings.RestoreUser(r.Context(), userID, req.HistoryID)
	if err != nil {
		slog.Error("restore settings", "user_id", userID, "history_id", req.HistoryID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "history entry not found")
		return
	}
	slog.Info("settings restored", "user_id", userID, "history_id", req.HistoryID, "schema", doc.Schema, "rev", doc.Rev)
	h.publishDoc(userID.String(), doc, changed, "")
	writeJSON(w, http.StatusOK, toWriteResponse(doc))
}

func (h *Handler) restoreAll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		At     time.Time `json:"at"`
		Schema int       `json:"schema"`
	}
	if err := decodeJSON(r, &req); err != nil || req.At.IsZero() || req.Schema < 1 {
		writeError(w, http.StatusBadRequest, "at and schema are required")
		return
	}
	restored, skipped, err := h.settings.RestoreAt(r.Context(), req.At, req.Schema)
	for _, res := range restored {
		h.publishDoc(res.Doc.UserID.String(), res.Doc, res.Changed, "")
	}
	if err != nil {
		slog.Error("bulk restore settings", "at", req.At, "schema", req.Schema, "restored", len(restored), "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	slog.Info("settings bulk restored", "at", req.At, "schema", req.Schema, "restored", len(restored), "skipped", skipped)
	writeJSON(w, http.StatusOK, struct {
		Restored int `json:"restored"`
		Skipped  int `json:"skipped"`
	}{Restored: len(restored), Skipped: skipped})
}
