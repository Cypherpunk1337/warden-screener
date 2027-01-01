package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"warden/internal/localuser"

	"warden/services/settings/internal/database"
	"warden/services/settings/internal/events"
	"warden/services/settings/internal/mergepatch"
)

const (
	maxDrawingIDLength = 64
	maxMarketLength    = 128
)

type drawingItem struct {
	ID        string          `json:"id"`
	Market    string          `json:"market"`
	Data      json.RawMessage `json:"data"`
	UpdatedAt time.Time       `json:"updated_at"`
}

type drawingUpsert struct {
	Market string          `json:"market"`
	Data   json.RawMessage `json:"data"`
}

type patchDrawingsRequest struct {
	Items map[string]json.RawMessage `json:"items"`
}

func (h *Handler) listDrawings(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID
	markets := r.URL.Query()["market"]
	if markets == nil {
		markets = []string{}
	}
	list, err := h.drawings.List(r.Context(), userID, markets)
	if err != nil {
		slog.Error("list drawings", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	items := make([]drawingItem, len(list))
	for i, d := range list {
		items[i] = drawingItem{ID: d.ID, Market: d.Market, Data: d.Data, UpdatedAt: d.UpdatedAt}
	}
	writeJSON(w, http.StatusOK, struct {
		Items []drawingItem `json:"items"`
	}{Items: items})
}

func (h *Handler) patchDrawings(w http.ResponseWriter, r *http.Request) {
	userID := localuser.ID

	var req patchDrawingsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeBodyError(w, err)
		return
	}
	if len(req.Items) == 0 {
		writeError(w, http.StatusBadRequest, "items must not be empty")
		return
	}

	var upserts []database.Drawing
	var deletes []string
	for id, raw := range req.Items {
		if id == "" || len(id) > maxDrawingIDLength {
			writeError(w, http.StatusBadRequest, "invalid drawing id")
			return
		}
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			deletes = append(deletes, id)
			continue
		}
		var item drawingUpsert
		if err := json.Unmarshal(raw, &item); err != nil {
			writeError(w, http.StatusBadRequest, "invalid drawing "+id)
			return
		}
		if item.Market == "" || len(item.Market) > maxMarketLength {
			writeError(w, http.StatusBadRequest, "invalid market for drawing "+id)
			return
		}
		if _, err := mergepatch.DecodeObject(item.Data); err != nil {
			writeError(w, http.StatusBadRequest, "drawing "+id+" data must be a json object")
			return
		}
		if h.opts.DrawingMaxBytes > 0 && len(item.Data) > h.opts.DrawingMaxBytes {
			writeError(w, http.StatusRequestEntityTooLarge, "drawing "+id+" too large")
			return
		}
		upserts = append(upserts, database.Drawing{ID: id, Market: item.Market, Data: item.Data})
	}

	markets, err := h.drawings.Apply(r.Context(), userID, upserts, deletes, h.opts.DrawingsMaxPerUser)
	if errors.Is(err, database.ErrDrawingsQuota) {
		writeCodedError(w, http.StatusUnprocessableEntity, "DRAWINGS_LIMIT", "drawings limit exceeded")
		return
	}
	if err != nil {
		slog.Error("patch drawings", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if len(markets) > 0 {
		h.events.SettingsUpdated(events.SettingsUpdated{
			UserID:  userID.String(),
			Kind:    events.KindDrawings,
			Origin:  clientID(r),
			Markets: markets,
		})
	}
	writeJSON(w, http.StatusOK, struct {
		Markets []string `json:"markets"`
	}{Markets: markets})
}
